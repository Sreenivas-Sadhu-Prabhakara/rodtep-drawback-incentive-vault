package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/rodtep-drawback-incentive-vault/internal/incentive"
)

// maxBodyBytes caps every request body. A shipping bill of 200 lines is well
// inside this.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and
// talks to /api on the same loopback address.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	// A page in another tab can send a "simple" cross-site POST to a loopback
	// port. Insisting on a JSON content type forces a CORS preflight, which
	// this server never answers, so such a request cannot change the vault.
	if r.Method == http.MethodPost || r.Method == http.MethodPut {
		if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, errors.New("send the request as application/json"))
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/dashboard", s.handleDashboard)
	s.mux.HandleFunc("POST /api/estimate", s.handleEstimate)
	s.mux.HandleFunc("GET /api/shipping-bills.csv", s.handleBillsCSV)
	s.mux.HandleFunc("GET /api/scrips.csv", s.handleScripsCSV)

	s.mux.HandleFunc("PUT /api/bill", s.handlePutBill)
	s.mux.HandleFunc("DELETE /api/bill", s.handleDeleteBill)
	s.mux.HandleFunc("PUT /api/scrip", s.handlePutScrip)
	s.mux.HandleFunc("DELETE /api/scrip", s.handleDeleteScrip)
	s.mux.HandleFunc("POST /api/movement", s.handleAddMovement)
	s.mux.HandleFunc("DELETE /api/movement", s.handleDeleteMovement)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
}

// ---------- reads ----------

type stateResponse struct {
	Today    incentive.Date     `json:"today"`
	DataFile string             `json:"dataFile"`
	Business string             `json:"business"`
	Settings incentive.Settings `json:"settings"`
	Defaults incentive.Settings `json:"defaults"`
	// Stale names saved settings a later rule has overtaken, for the
	// interface to offer the current figure in one action.
	Stale  []incentive.StaleSetting `json:"stale"`
	Bills  []incentive.ShippingBill `json:"shippingBills"`
	Scrips []incentive.Scrip        `json:"scrips"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{Today: incentive.Today(), DataFile: s.store.Path(), Defaults: incentive.DefaultSettings()}
	s.store.Read(func(v *incentive.Register) {
		out.Business = v.Business
		out.Settings = v.Settings
		out.Stale = v.Settings.Stale()
		out.Bills = append([]incentive.ShippingBill{}, v.Bills...)
		out.Scrips = append([]incentive.Scrip{}, v.Scrips...)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out incentive.Dashboard
	s.store.Read(func(v *incentive.Register) { out = v.DashboardAt(asOf) })
	writeJSON(w, http.StatusOK, out)
}

type estimateRequest struct {
	Lines   []incentive.Line `json:"lines"`
	Date    incentive.Date   `json:"date"`
	LEODate incentive.Date   `json:"leoDate"`
}

type estimateResponse struct {
	incentive.BillEstimate
	// RoDTEPUnconfirmed is set when the LEO (or, without one, the bill date)
	// is after the period RoDTEP is notified for.
	RoDTEPUnconfirmed bool           `json:"rodtepUnconfirmed"`
	RoDTEPNotifiedTo  incentive.Date `json:"rodtepNotifiedTo"`
}

// handleEstimate works out a shipping bill that has not been saved, so the
// form can show the arithmetic as the owner types.
func (s *Server) handleEstimate(w http.ResponseWriter, r *http.Request) {
	var in estimateRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if len(in.Lines) > 200 {
		writeError(w, http.StatusBadRequest, errors.New("a shipping bill can have at most 200 lines"))
		return
	}
	var out estimateResponse
	s.store.Read(func(v *incentive.Register) {
		out.BillEstimate = incentive.EstimateBill(in.Lines, v.Settings)
		out.RoDTEPUnconfirmed = v.Settings.RoDTEPUnconfirmed(in.Date, in.LEODate)
		out.RoDTEPNotifiedTo = v.Settings.RoDTEPNotifiedTo
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleBillsCSV(w http.ResponseWriter, r *http.Request) {
	s.csv(w, r, "shipping-bills", (*incentive.Register).WriteBillsCSV)
}

func (s *Server) handleScripsCSV(w http.ResponseWriter, r *http.Request) {
	s.csv(w, r, "scrips", (*incentive.Register).WriteScripsCSV)
}

func (s *Server) csv(w http.ResponseWriter, r *http.Request, name string, write func(*incentive.Register, io.Writer, incentive.Date) error) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.csv"`, name, asOf))
	s.store.Read(func(v *incentive.Register) { _ = write(v, w, asOf) })
}

// ---------- writes ----------

// change runs one edit and answers with the fresh state, or a 400 naming
// what was wrong.
func (s *Server) change(w http.ResponseWriter, r *http.Request, fn func(v *incentive.Register) error) {
	if err := s.store.Write(fn); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handlePutBill(w http.ResponseWriter, r *http.Request) {
	var in incentive.ShippingBill
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	replace := r.URL.Query().Get("replace")
	s.change(w, r, func(v *incentive.Register) error { return v.PutBill(in, replace) })
}

func (s *Server) handleDeleteBill(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	s.change(w, r, func(v *incentive.Register) error { return v.DeleteBill(key) })
}

func (s *Server) handlePutScrip(w http.ResponseWriter, r *http.Request) {
	var in incentive.Scrip
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	replace := r.URL.Query().Get("replace")
	s.change(w, r, func(v *incentive.Register) error { return v.PutScrip(in, replace) })
}

func (s *Server) handleDeleteScrip(w http.ResponseWriter, r *http.Request) {
	number := r.URL.Query().Get("number")
	s.change(w, r, func(v *incentive.Register) error { return v.DeleteScrip(number) })
}

func (s *Server) handleAddMovement(w http.ResponseWriter, r *http.Request) {
	var in incentive.Movement
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	number := r.URL.Query().Get("scrip")
	s.change(w, r, func(v *incentive.Register) error { return v.AddMovement(number, in) })
}

func (s *Server) handleDeleteMovement(w http.ResponseWriter, r *http.Request) {
	number := r.URL.Query().Get("scrip")
	index, err := strconv.Atoi(r.URL.Query().Get("index"))
	if err != nil {
		writeError(w, http.StatusBadRequest, errors.New("index must be a whole number"))
		return
	}
	s.change(w, r, func(v *incentive.Register) error { return v.DeleteMovement(number, index) })
}

type settingsRequest struct {
	Business string             `json:"business"`
	Settings incentive.Settings `json:"settings"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	business := strings.TrimSpace(in.Business)
	if len([]rune(business)) > 120 {
		writeError(w, http.StatusBadRequest, errors.New("the business name is longer than 120 characters"))
		return
	}
	s.change(w, r, func(v *incentive.Register) error {
		if err := v.PutSettings(in.Settings); err != nil {
			return err
		}
		v.Business = business
		return nil
	})
}

// ---------- plumbing ----------

// asOfParam reads the day being asked about; absent means today. Looking
// ahead answers "what will have expired by the end of next month?".
func asOfParam(r *http.Request) (incentive.Date, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("asOf"))
	if raw == "" {
		return incentive.Today(), nil
	}
	return incentive.ParseDate(raw)
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
