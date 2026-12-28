package main

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/rodtep-drawback-incentive-vault/internal/incentive"
)

func newTestServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vault.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewServer(store, ui))
	t.Cleanup(srv.Close)
	return srv, path
}

func call(t *testing.T, srv *httptest.Server, method, path, body string) (int, map[string]any, string) {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	raw := string(data)
	out := map[string]any{}
	if strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(data, &out); err != nil {
			t.Fatalf("%s %s: %v\n%s", method, path, err, raw)
		}
	}
	return res.StatusCode, out, raw
}

const billJSON = `{"number":"1234567","port":"INNSA1","date":"2026-03-10","leoDate":"2026-03-12","buyer":"","notes":"",
 "lines":[{"tariff":"62034200","description":"Cotton trousers","qty":"1200","unit":"PCS","fob":"840000",
   "rodtepRate":"4.3","rodtepCapPerUnit":"30","drawbackRate":"1.5","drawbackCapPerUnit":"0"},
  {"tariff":"62052000","description":"Cotton shirts","qty":"400","unit":"PCS","fob":"160000",
   "rodtepRate":"0.9","rodtepCapPerUnit":"0","drawbackRate":"0.15","drawbackCapPerUnit":"0"}],
 "rodtep":{"claimedOn":"","scripNo":"","credited":"0"},"drawback":{"receivedOn":"","amount":"0"}}`

func TestServesInterface(t *testing.T) {
	srv, _ := newTestServer(t)
	code, _, body := call(t, srv, "GET", "/", "")
	if code != 200 || !strings.Contains(body, "<title>RoDTEP &amp; Drawback Incentive Vault") {
		t.Fatalf("index %d", code)
	}
	res, err := http.Get(srv.URL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing nosniff")
	}
}

func TestEstimateEndpoint(t *testing.T) {
	srv, _ := newTestServer(t)
	var bill map[string]any
	if err := json.Unmarshal([]byte(billJSON), &bill); err != nil {
		t.Fatal(err)
	}
	lines, _ := json.Marshal(map[string]any{"lines": bill["lines"]})
	code, out, raw := call(t, srv, "POST", "/api/estimate", string(lines))
	if code != 200 {
		t.Fatalf("%d %s", code, raw)
	}
	if out["rodtep"] != "37440.00" || out["drawback"] != "12840.00" || out["total"] != "50280.00" {
		t.Fatalf("estimate %v", out)
	}
	if code, _, _ = call(t, srv, "POST", "/api/estimate", `{"lines":[{"fob":"abc"}]}`); code != 400 {
		t.Errorf("bad amount: %d", code)
	}
}

func TestBillAndScripLifecycle(t *testing.T) {
	srv, path := newTestServer(t)

	code, out, raw := call(t, srv, "PUT", "/api/bill", billJSON)
	if code != 200 || len(out["shippingBills"].([]any)) != 1 {
		t.Fatalf("put bill %d %s", code, raw)
	}
	if code, _, _ = call(t, srv, "PUT", "/api/bill", billJSON); code != 400 {
		t.Errorf("duplicate bill: %d", code)
	}
	edited := strings.Replace(billJSON, `"buyer":""`, `"buyer":"Acme GmbH"`, 1)
	if code, _, raw = call(t, srv, "PUT", "/api/bill?replace=INNSA1/1234567", edited); code != 200 || !strings.Contains(raw, "Acme GmbH") {
		t.Fatalf("edit bill %d %s", code, raw)
	}

	code, out, _ = call(t, srv, "GET", "/api/dashboard?asOf=2027-02-01", "")
	if code != 200 {
		t.Fatal(code)
	}
	totals := out["totals"].(map[string]any)
	if totals["rodtepUnrecorded"] != "37440.00" || totals["drawbackPending"] != "12840.00" {
		t.Fatalf("totals %v", totals)
	}
	if alerts := out["alerts"].([]any); len(alerts) != 2 {
		t.Fatalf("alerts %v", alerts)
	}

	scrip := `{"number":"2026RD0001","generatedOn":"2026-05-02","expiresOn":"","amount":"37440","shippingBills":["INNSA1/1234567"],"notes":""}`
	if code, _, raw = call(t, srv, "PUT", "/api/scrip", scrip); code != 200 {
		t.Fatalf("put scrip %d %s", code, raw)
	}
	move := `{"date":"2026-06-01","kind":"transferred","amount":"20000","ref":"IEC 0123456789","proceeds":"19300"}`
	if code, _, raw = call(t, srv, "POST", "/api/movement?scrip=2026RD0001", move); code != 200 {
		t.Fatalf("movement %d %s", code, raw)
	}
	tooMuch := `{"date":"2026-06-02","kind":"utilised","amount":"20000","ref":"BE 1","proceeds":"0"}`
	if code, out, _ = call(t, srv, "POST", "/api/movement?scrip=2026RD0001", tooMuch); code != 400 || !strings.Contains(out["error"].(string), "₹17,440.00 left") {
		t.Fatalf("over-debit %d %v", code, out)
	}

	code, out, _ = call(t, srv, "GET", "/api/dashboard?asOf=2028-04-20", "")
	totals = out["totals"].(map[string]any)
	if totals["scripAtRisk"] != "17440.00" || totals["saleDiscount"] != "700.00" {
		t.Fatalf("scrip totals %v", totals)
	}

	// it is on disk, with owner-only permissions, and reloads
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("data file mode %v", info.Mode().Perm())
	}
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	store.Read(func(v *incentive.Register) {
		if len(v.Scrips) != 1 || len(v.Scrips[0].Movements) != 1 || v.Bills[0].Buyer != "Acme GmbH" {
			t.Errorf("reloaded %+v", v)
		}
	})

	if code, _, raw = call(t, srv, "GET", "/api/shipping-bills.csv?asOf=2026-12-08", ""); code != 200 || !strings.Contains(raw, "62034200") {
		t.Errorf("bills csv %d %s", code, raw)
	}
	if code, _, raw = call(t, srv, "GET", "/api/scrips.csv", ""); code != 200 || !strings.Contains(raw, "2026RD0001") {
		t.Errorf("scrips csv %d %s", code, raw)
	}

	if code, _, _ = call(t, srv, "DELETE", "/api/movement?scrip=2026RD0001&index=0", ""); code != 200 {
		t.Errorf("delete movement %d", code)
	}
	if code, _, _ = call(t, srv, "DELETE", "/api/movement?scrip=2026RD0001&index=x", ""); code != 400 {
		t.Errorf("bad index %d", code)
	}
	if code, _, _ = call(t, srv, "DELETE", "/api/scrip?number=2026RD0001", ""); code != 200 {
		t.Errorf("delete scrip %d", code)
	}
	if code, out, _ = call(t, srv, "DELETE", "/api/bill?key=INNSA1/1234567", ""); code != 200 || len(out["shippingBills"].([]any)) != 0 {
		t.Errorf("delete bill %d", code)
	}
}

func TestSettingsEndpoint(t *testing.T) {
	srv, _ := newTestServer(t)
	body := `{"business":"Shree Exports","settings":{"scripValidityMonths":24,"scripCreateMonths":12,"rodtepNotifiedTo":"2026-12-31","tiers":[7,90],"drawbackMinRate":"1","drawbackMinAmount":"500","drawbackFollowUpDays":45}}`
	code, out, raw := call(t, srv, "PUT", "/api/settings", body)
	if code != 200 || out["business"] != "Shree Exports" {
		t.Fatalf("%d %s", code, raw)
	}
	tiers := out["settings"].(map[string]any)["tiers"].([]any)
	if tiers[0].(float64) != 90 {
		t.Errorf("tiers %v", tiers)
	}
	bad := strings.Replace(body, `"scripCreateMonths":12`, `"scripCreateMonths":0`, 1)
	if code, _, _ = call(t, srv, "PUT", "/api/settings", bad); code != 400 {
		t.Errorf("bad settings %d", code)
	}
	unknown := strings.Replace(body, `"business"`, `"bogus":1,"business"`, 1)
	if code, _, _ = call(t, srv, "PUT", "/api/settings", unknown); code != 400 {
		t.Errorf("unknown field %d", code)
	}
}

func TestRefusesNonJSONWrites(t *testing.T) {
	srv, _ := newTestServer(t)
	res, err := http.Post(srv.URL+"/api/estimate", "text/plain", strings.NewReader(`{"lines":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain write got %d", res.StatusCode)
	}
	if code, _, _ := call(t, srv, "GET", "/api/dashboard?asOf=08-12-2026", ""); code != 400 {
		t.Errorf("bad asOf %d", code)
	}
}

func TestOpenStoreRejectsCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("corrupt file accepted")
	}
}

func TestADataFileFromAnEarlierVersionOpensUnchanged(t *testing.T) {
	// Saved before 29 December 2026: a claim window setting, the old 12-month
	// scrip default, and a bill with only "claimedOn". It must open and keep
	// every record; the old default 12 is read as the two years in force, so
	// a scrip created on 10 February 2025 is usable to 10 February 2027 and
	// not shown as lost (review, 29 December 2026).
	path := filepath.Join(t.TempDir(), "old.json")
	old := `{"business":"","settings":{"claimWindowDays":365,"scripValidityMonths":12,"tiers":[60,30,7],"drawbackMinRate":"1","drawbackMinAmount":"500","drawbackFollowUpDays":30},
	"shippingBills":[{"number":"1234567","port":"INNSA1","date":"2026-03-10","leoDate":"2026-03-12","buyer":"","notes":"",
	"lines":[{"tariff":"62034200","description":"x","qty":"1200","unit":"PCS","fob":"840000","rodtepRate":"4.3","rodtepCapPerUnit":"30","drawbackRate":"1.5","drawbackCapPerUnit":"0"}],
	"rodtep":{"claimedOn":"2026-04-01","scripNo":"","credited":"0"},"drawback":{"receivedOn":"","amount":"0"}}],
	"scrips":[{"number":"SCR1","generatedOn":"2025-02-10","expiresOn":"","amount":"50000","shippingBills":[],"movements":[{"date":"2026-01-10","kind":"utilised","amount":"10000","ref":"BE 1","proceeds":"0"}],"notes":""}]}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	st.Read(func(v *incentive.Register) {
		if v.Bills[0].RoDTEP.ClaimedOn != "2026-04-01" || len(v.Scrips) != 1 || len(v.Scrips[0].Movements) != 1 {
			t.Errorf("saved values changed: %+v", v)
		}
		if v.Settings.ScripValidityMonths != 24 || len(v.Settings.Stale()) != 0 {
			t.Errorf("the old default 12 should be read as 24 months: %+v", v.Settings)
		}
		ss := v.ScripStatusAt(v.Scrips[0], "2026-12-29")
		if ss.ExpiresOn != "2027-02-10" || ss.State == incentive.ScripExpired || ss.Balance.Decimal() != "40000.00" {
			t.Errorf("a scrip created 10 February 2025 runs to 10 February 2027 with 40,000 left: %+v", ss)
		}
		bs := v.BillStatusAt(v.Bills[0], "2027-06-01")
		if bs.ClaimState != incentive.ClaimUnrecorded || bs.Estimate.RoDTEP.Decimal() != "36000.00" {
			t.Errorf("old bill %+v", bs)
		}
	})
}
