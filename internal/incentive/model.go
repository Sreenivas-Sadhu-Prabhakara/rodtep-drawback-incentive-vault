package incentive

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// The dated rules this tool applies. Each sits here once, with its source and
// the day it took effect; README.md carries the same rows with the URLs.
const (
	// DefaultScripValidityMonths: a duty-credit e-scrip is valid for two
	// years from the day it is created in the ICEGATE ledger, and the date
	// does not change on transfer. Notification 79/2022-Customs (N.T.) of 15
	// September 2022 put "two years" in place of "one year" in regulations
	// 6(2) and 7(3) of the Customs (Electronic Duty Credit Ledger)
	// Regulations, 2021.
	DefaultScripValidityMonths = 24
	// ScripTwoYearsFrom is that notification's date. A scrip created before
	// it is computed at ScripValidityMonthsBefore, the one year the
	// regulations said until then; a typed ICEGATE expiry wins over both.
	ScripTwoYearsFrom         Date = "2022-09-15"
	ScripValidityMonthsBefore      = 12
	// OldDefaultScripValidityMonths is what this tool shipped until 29
	// December 2026. A file saved then is read at 24 (Normalise); a 12 typed
	// since is kept and flagged (Stale).
	OldDefaultScripValidityMonths = 12

	// DefaultScripCreateMonths: RoDTEP is claimed in the shipping bill itself
	// (RODTEPY, item by item, at the time of export). Customs then generates
	// a scroll, and the exporter has one year from the scroll to create the
	// e-scrip on ICEGATE; after that ICEGATE creates it, combined by customs
	// station. Customs (Electronic Duty Credit Ledger) Regulations, 2021;
	// Indian Trade Portal FAQ.
	DefaultScripCreateMonths = 12

	// DefaultRoDTEPNotifiedTo: RoDTEP (DGFT Notification 41/2026-27, Appendix
	// 4R/4RE) is notified only for a Let Export Order dated up to 31 December
	// 2026; CBIC Circular 55/2026-Customs (10 December 2026) makes the LEO
	// date decide. No extension found by 29 December 2026. A later LEO shows
	// "scheme validity not confirmed" instead of an amount, until the owner
	// moves this date for a new notification.
	DefaultRoDTEPNotifiedTo Date = "2026-12-31"
)

// Settings are the figures the owner can change. Every default is labelled
// in the interface as indicative: check current rules.
type Settings struct {
	// ScripValidityMonths is how long a RoDTEP e-scrip created on or after
	// ScripTwoYearsFrom stays usable, when the owner has not typed the expiry
	// ICEGATE shows. Default DefaultScripValidityMonths.
	ScripValidityMonths int `json:"scripValidityMonths"`
	// ScripCreateMonths is how long after the scroll the exporter may create
	// the e-scrip before ICEGATE creates it. Default DefaultScripCreateMonths.
	ScripCreateMonths int `json:"scripCreateMonths"`
	// RoDTEPNotifiedTo is the last LEO date RoDTEP is notified for.
	RoDTEPNotifiedTo Date `json:"rodtepNotifiedTo"`
	// Tiers are the reminder points in days before a deadline, largest first.
	Tiers []int `json:"tiers"`
	// DrawbackMinRate and DrawbackMinAmount describe the minimum-drawback
	// rule: drawback below DrawbackMinRate of FOB is not payable unless the
	// shipment's drawback exceeds DrawbackMinAmount. Defaults 1% and ₹500 —
	// check current rules.
	DrawbackMinRate   Rate  `json:"drawbackMinRate"`
	DrawbackMinAmount Paise `json:"drawbackMinAmount"`
	// DrawbackFollowUpDays is when a drawback still not credited after LEO is
	// worth chasing. A convention of this tool, not a rule.
	DrawbackFollowUpDays int `json:"drawbackFollowUpDays"`
}

// DefaultSettings are the starting figures.
func DefaultSettings() Settings {
	return Settings{
		ScripValidityMonths:  DefaultScripValidityMonths,
		ScripCreateMonths:    DefaultScripCreateMonths,
		RoDTEPNotifiedTo:     DefaultRoDTEPNotifiedTo,
		Tiers:                []int{60, 30, 7},
		DrawbackMinRate:      1000,  // 1%
		DrawbackMinAmount:    50000, // ₹500
		DrawbackFollowUpDays: 30,
	}
}

// Validate checks the settings and sorts the tiers largest first.
func (s *Settings) Validate() error {
	if s.ScripCreateMonths < 1 || s.ScripCreateMonths > 120 {
		return errors.New("the time to create a scrip must be between 1 and 120 months")
	}
	if s.RoDTEPNotifiedTo.IsZero() || !s.RoDTEPNotifiedTo.Valid() {
		return errors.New("give the last LEO date RoDTEP is notified for, as YYYY-MM-DD")
	}
	if s.ScripValidityMonths < 1 || s.ScripValidityMonths > 120 {
		return errors.New("scrip validity must be between 1 and 120 months")
	}
	if s.DrawbackFollowUpDays < 0 || s.DrawbackFollowUpDays > 3660 {
		return errors.New("the drawback follow-up must be between 0 and 3660 days")
	}
	if len(s.Tiers) == 0 || len(s.Tiers) > 5 {
		return errors.New("give between one and five reminder tiers")
	}
	seen := map[int]bool{}
	for _, t := range s.Tiers {
		if t < 1 || t > 365 {
			return errors.New("each reminder tier must be between 1 and 365 days")
		}
		if seen[t] {
			return fmt.Errorf("reminder tier %d is listed twice", t)
		}
		seen[t] = true
	}
	sort.Sort(sort.Reverse(sort.IntSlice(s.Tiers)))
	return nil
}

// Line is one item on a shipping bill, with the rates the owner looked up for
// its tariff line: RoDTEP from Appendix 4R, drawback from the All Industry
// Rates schedule. A cap is per unit of the line's quantity; zero means none.
type Line struct {
	Tariff       string `json:"tariff"`
	Description  string `json:"description"`
	Qty          Qty    `json:"qty"`
	Unit         string `json:"unit"`
	FOB          Paise  `json:"fob"`
	RoDTEPRate   Rate   `json:"rodtepRate"`
	RoDTEPCap    Paise  `json:"rodtepCapPerUnit"`
	DrawbackRate Rate   `json:"drawbackRate"`
	DrawbackCap  Paise  `json:"drawbackCapPerUnit"`
}

// RoDTEPClaim is what happened to RoDTEP on a shipping bill. Declared says
// whether RoDTEP (RODTEPY) was claimed in the shipping bill at export: "yes",
// "no", or "" when not recorded. ScrollOn is the day customs generated the
// scroll; a ScripNo means the e-scrip exists.
//
// ClaimedOn is kept only for registers saved by earlier versions, which asked
// for a "RoDTEP claimed on" date as if a claim were filed after export. It is
// read, shown and saved back unchanged, and decides nothing.
type RoDTEPClaim struct {
	Declared  string `json:"declared"`
	ScrollOn  Date   `json:"scrollOn"`
	ClaimedOn Date   `json:"claimedOn"`
	ScripNo   string `json:"scripNo"`
	Credited  Paise  `json:"credited"`
}

// Declared values.
const (
	DeclaredYes = "yes"
	DeclaredNo  = "no"
)

// DrawbackReceipt is the drawback credited to the bank account, if any.
type DrawbackReceipt struct {
	ReceivedOn Date  `json:"receivedOn"`
	Amount     Paise `json:"amount"`
}

// ShippingBill is one export, keyed by port and shipping bill number.
type ShippingBill struct {
	Number   string          `json:"number"`
	Port     string          `json:"port"`
	Date     Date            `json:"date"`
	LEODate  Date            `json:"leoDate"`
	Buyer    string          `json:"buyer"`
	Lines    []Line          `json:"lines"`
	RoDTEP   RoDTEPClaim     `json:"rodtep"`
	Drawback DrawbackReceipt `json:"drawback"`
	Notes    string          `json:"notes"`
}

// Key identifies a shipping bill: "INNSA1/1234567".
func (b ShippingBill) Key() string { return b.Port + "/" + b.Number }

// Movement is one debit against a scrip: utilised to pay duty on an import,
// or transferred (sold) to another importer.
type Movement struct {
	Date     Date   `json:"date"`
	Kind     string `json:"kind"`
	Amount   Paise  `json:"amount"`
	Ref      string `json:"ref"`
	Proceeds Paise  `json:"proceeds"`
}

// Movement kinds.
const (
	Utilised    = "utilised"
	Transferred = "transferred"
)

// Scrip is a RoDTEP e-scrip in the ICEGATE electronic duty credit ledger.
type Scrip struct {
	Number        string     `json:"number"`
	GeneratedOn   Date       `json:"generatedOn"`
	ExpiresOn     Date       `json:"expiresOn"`
	Amount        Paise      `json:"amount"`
	ShippingBills []string   `json:"shippingBills"`
	Movements     []Movement `json:"movements"`
	Notes         string     `json:"notes"`
}

// Register is everything the vault keeps.
type Register struct {
	Business string         `json:"business"`
	Settings Settings       `json:"settings"`
	Bills    []ShippingBill `json:"shippingBills"`
	Scrips   []Scrip        `json:"scrips"`
}

// New is an empty register with default settings.
func New() *Register {
	return &Register{Settings: DefaultSettings(), Bills: []ShippingBill{}, Scrips: []Scrip{}}
}

// Normalise repairs a register loaded from disk: missing settings take their
// defaults and nil slices become empty ones.
func (r *Register) Normalise() {
	d := DefaultSettings()
	s := &r.Settings
	// A register saved before 29 December 2026 has no scripCreateMonths, and
	// its 12 is that version's default, not a choice: since 15 September 2022
	// the rule is two years. Left at 12, scrips valid for another year showed
	// as expired and "lost". A 12 saved by this version is kept and flagged.
	if s.ScripCreateMonths == 0 && s.ScripValidityMonths == OldDefaultScripValidityMonths {
		s.ScripValidityMonths = DefaultScripValidityMonths
	}
	if s.ScripCreateMonths == 0 {
		s.ScripCreateMonths = d.ScripCreateMonths
	}
	if s.RoDTEPNotifiedTo.IsZero() {
		s.RoDTEPNotifiedTo = d.RoDTEPNotifiedTo
	}
	if s.ScripValidityMonths == 0 {
		s.ScripValidityMonths = d.ScripValidityMonths
	}
	if len(s.Tiers) == 0 {
		s.Tiers = d.Tiers
	}
	sort.Sort(sort.Reverse(sort.IntSlice(s.Tiers)))
	if r.Bills == nil {
		r.Bills = []ShippingBill{}
	}
	if r.Scrips == nil {
		r.Scrips = []Scrip{}
	}
	for i := range r.Scrips {
		if r.Scrips[i].Movements == nil {
			r.Scrips[i].Movements = []Movement{}
		}
	}
}

var (
	tariffPattern = regexp.MustCompile(`^[0-9]{8}$`)
	codePattern   = regexp.MustCompile(`^[A-Za-z0-9/-]{1,30}$`)
)

func clean(s string, max int) (string, error) {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > max {
		return "", fmt.Errorf("%.20q… is longer than %d characters", s, max)
	}
	return s, nil
}

func validDate(d Date, what string, required bool) error {
	if d.IsZero() {
		if required {
			return fmt.Errorf("%s is required", what)
		}
		return nil
	}
	if !d.Valid() {
		return fmt.Errorf("%s %q is not a date in the form YYYY-MM-DD", what, d)
	}
	return nil
}

// Validate checks a shipping bill and tidies its text fields.
func (b *ShippingBill) Validate() error {
	var err error
	if b.Number = strings.TrimSpace(b.Number); !codePattern.MatchString(b.Number) {
		return errors.New("shipping bill number is required: letters, digits, / or -")
	}
	if b.Port = strings.ToUpper(strings.TrimSpace(b.Port)); !codePattern.MatchString(b.Port) {
		return errors.New("port code is required, for example INNSA1")
	}
	if err = validDate(b.Date, "shipping bill date", true); err != nil {
		return err
	}
	if err = validDate(b.LEODate, "LEO date", false); err != nil {
		return err
	}
	if !b.LEODate.IsZero() && b.LEODate.Before(b.Date) {
		return errors.New("the LEO date cannot be before the shipping bill date")
	}
	if b.Buyer, err = clean(b.Buyer, 120); err != nil {
		return err
	}
	if b.Notes, err = clean(b.Notes, 1000); err != nil {
		return err
	}
	if len(b.Lines) == 0 {
		return errors.New("a shipping bill needs at least one line")
	}
	if len(b.Lines) > 200 {
		return errors.New("a shipping bill can have at most 200 lines")
	}
	for i := range b.Lines {
		l := &b.Lines[i]
		n := i + 1
		if l.Tariff = strings.ReplaceAll(strings.TrimSpace(l.Tariff), " ", ""); !tariffPattern.MatchString(l.Tariff) {
			return fmt.Errorf("line %d: the tariff item must be 8 digits", n)
		}
		if l.Description, err = clean(l.Description, 200); err != nil {
			return fmt.Errorf("line %d: %w", n, err)
		}
		if l.Unit, err = clean(l.Unit, 12); err != nil {
			return fmt.Errorf("line %d: %w", n, err)
		}
		if l.FOB <= 0 {
			return fmt.Errorf("line %d: the FOB value must be more than nothing", n)
		}
		if (l.RoDTEPCap > 0 || l.DrawbackCap > 0) && l.Qty <= 0 {
			return fmt.Errorf("line %d: a per-unit cap needs the quantity", n)
		}
		if l.RoDTEPRate < 0 || l.DrawbackRate < 0 || l.RoDTEPCap < 0 || l.DrawbackCap < 0 || l.Qty < 0 {
			return fmt.Errorf("line %d: rates, caps and quantities cannot be negative", n)
		}
	}
	c := &b.RoDTEP
	if err = validDate(c.ClaimedOn, "RoDTEP claim date", false); err != nil {
		return err
	}
	if c.Declared != "" && c.Declared != DeclaredYes && c.Declared != DeclaredNo {
		return errors.New(`whether RoDTEP was declared on the shipping bill must be "yes", "no" or blank`)
	}
	if err = validDate(c.ScrollOn, "scroll date", false); err != nil {
		return err
	}
	if !c.ScrollOn.IsZero() && c.ScrollOn.Before(b.Date) {
		return errors.New("the scroll cannot be dated before the shipping bill")
	}
	c.ScripNo = strings.TrimSpace(c.ScripNo)
	if c.Declared == DeclaredNo && (c.ScripNo != "" || !c.ScrollOn.IsZero()) {
		return errors.New("a scroll or scrip comes only from RoDTEP declared on the shipping bill: set declared to yes")
	}
	if c.Credited < 0 || b.Drawback.Amount < 0 {
		return errors.New("amounts cannot be negative")
	}
	if err = validDate(b.Drawback.ReceivedOn, "drawback received date", false); err != nil {
		return err
	}
	if b.Drawback.Amount > 0 && b.Drawback.ReceivedOn.IsZero() {
		return errors.New("a drawback amount received needs the date it was credited")
	}
	return nil
}

// ScripExpiry is the date the owner typed from ICEGATE, or else creation plus
// the validity that applied on the day the scrip was created.
func (r *Register) ScripExpiry(s Scrip) Date {
	if !s.ExpiresOn.IsZero() {
		return s.ExpiresOn
	}
	if s.GeneratedOn.Before(ScripTwoYearsFrom) {
		return s.GeneratedOn.AddMonths(ScripValidityMonthsBefore)
	}
	return s.GeneratedOn.AddMonths(r.Settings.ScripValidityMonths)
}

// RoDTEPUnconfirmed says whether RoDTEP is outside the notified period for a
// bill: the LEO date decides, and with none recorded the shipping bill date is
// a floor for it, since an LEO is never before the bill.
func (s Settings) RoDTEPUnconfirmed(sbDate, leo Date) bool {
	d := leo
	if d.IsZero() {
		d = sbDate
	}
	return !d.IsZero() && s.RoDTEPNotifiedTo.Before(d)
}

// StaleSetting is a saved figure that a later rule has overtaken.
type StaleSetting struct {
	Field   string `json:"field"`
	Saved   int    `json:"saved"`
	Current int    `json:"current"`
	Message string `json:"message"`
}

// Stale lists the saved settings still holding a default that was wrong.
// Nothing is changed: the owner takes the current figure with one action.
func (s Settings) Stale() []StaleSetting {
	out := []StaleSetting{}
	if s.ScripValidityMonths == OldDefaultScripValidityMonths {
		out = append(out, StaleSetting{
			Field: "scripValidityMonths", Saved: s.ScripValidityMonths, Current: DefaultScripValidityMonths,
			Message: "Your saved scrip validity is 12 months, the one year that applied before 15 September 2022. Since 15 September 2022 (Notification 79/2022-Customs (N.T.)) an e-scrip is valid for two years from the day it is created, so every scrip without a typed ICEGATE expiry is shown expiring a year early, and debits in its second year are refused.",
		})
	}
	return out
}

// debited is the face value already taken off a scrip.
func (s Scrip) debited() Paise {
	var total Paise
	for _, m := range s.Movements {
		total += m.Amount
	}
	return total
}

func (r *Register) validateScrip(s *Scrip) error {
	var err error
	if s.Number = strings.TrimSpace(s.Number); !codePattern.MatchString(s.Number) {
		return errors.New("scrip number is required: letters, digits, / or -")
	}
	if err = validDate(s.GeneratedOn, "scrip generation date", true); err != nil {
		return err
	}
	if err = validDate(s.ExpiresOn, "scrip expiry date", false); err != nil {
		return err
	}
	if !s.ExpiresOn.IsZero() && s.ExpiresOn.Before(s.GeneratedOn) {
		return errors.New("a scrip cannot expire before it is generated")
	}
	if s.Amount <= 0 {
		return errors.New("the scrip amount must be more than nothing")
	}
	if s.Notes, err = clean(s.Notes, 1000); err != nil {
		return err
	}
	bills := s.ShippingBills[:0:0]
	for _, k := range s.ShippingBills {
		if k = strings.TrimSpace(k); k != "" {
			bills = append(bills, k)
		}
	}
	s.ShippingBills = bills
	if s.Movements == nil {
		s.Movements = []Movement{}
	}
	expiry := r.ScripExpiry(*s)
	var total Paise
	for i := range s.Movements {
		if err := checkMovement(&s.Movements[i], s.GeneratedOn, expiry); err != nil {
			return fmt.Errorf("movement %d: %w", i+1, err)
		}
		total += s.Movements[i].Amount
	}
	if total > s.Amount {
		return fmt.Errorf("the movements debit %s, more than the scrip's %s", total, s.Amount)
	}
	return nil
}

func checkMovement(m *Movement, generated, expiry Date) error {
	var err error
	if err = validDate(m.Date, "date", true); err != nil {
		return err
	}
	if m.Date.Before(generated) {
		return errors.New("a scrip cannot be used before it is generated")
	}
	if expiry.Before(m.Date) {
		return fmt.Errorf("the scrip expired on %s and cannot be used or transferred after that", expiry)
	}
	if m.Kind != Utilised && m.Kind != Transferred {
		return errors.New(`kind must be "utilised" or "transferred"`)
	}
	if m.Amount <= 0 {
		return errors.New("the amount must be more than nothing")
	}
	if m.Proceeds < 0 {
		return errors.New("proceeds cannot be negative")
	}
	if m.Kind == Utilised && m.Proceeds != 0 {
		return errors.New("only a transfer has sale proceeds")
	}
	if m.Ref, err = clean(m.Ref, 120); err != nil {
		return err
	}
	return nil
}

// PutBill adds a shipping bill, or replaces the one at replaceKey.
func (r *Register) PutBill(b ShippingBill, replaceKey string) error {
	if err := b.Validate(); err != nil {
		return err
	}
	at := -1
	for i, existing := range r.Bills {
		if existing.Key() == replaceKey && replaceKey != "" {
			at = i
			continue
		}
		if existing.Key() == b.Key() {
			return fmt.Errorf("shipping bill %s is already in the vault", b.Key())
		}
	}
	if replaceKey != "" && at < 0 {
		return fmt.Errorf("shipping bill %s is not in the vault", replaceKey)
	}
	if at >= 0 {
		r.Bills[at] = b
	} else {
		r.Bills = append(r.Bills, b)
	}
	sort.SliceStable(r.Bills, func(i, j int) bool { return r.Bills[i].Date > r.Bills[j].Date })
	return nil
}

// DeleteBill removes a shipping bill.
func (r *Register) DeleteBill(key string) error {
	for i, b := range r.Bills {
		if b.Key() == key {
			r.Bills = append(r.Bills[:i], r.Bills[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("shipping bill %s is not in the vault", key)
}

// PutScrip adds a scrip, or replaces the one numbered replaceNo. A
// replacement keeps the movements already recorded unless the incoming scrip
// carries its own.
func (r *Register) PutScrip(s Scrip, replaceNo string) error {
	at := -1
	for i, existing := range r.Scrips {
		if replaceNo != "" && existing.Number == replaceNo {
			at = i
		}
	}
	if replaceNo != "" && at < 0 {
		return fmt.Errorf("scrip %s is not in the vault", replaceNo)
	}
	if at >= 0 && s.Movements == nil {
		s.Movements = r.Scrips[at].Movements
	}
	if err := r.validateScrip(&s); err != nil {
		return err
	}
	for i, existing := range r.Scrips {
		if i != at && existing.Number == s.Number {
			return fmt.Errorf("scrip %s is already in the vault", s.Number)
		}
	}
	if at >= 0 {
		r.Scrips[at] = s
	} else {
		r.Scrips = append(r.Scrips, s)
	}
	sort.SliceStable(r.Scrips, func(i, j int) bool { return r.Scrips[i].GeneratedOn > r.Scrips[j].GeneratedOn })
	return nil
}

// DeleteScrip removes a scrip and its movements.
func (r *Register) DeleteScrip(number string) error {
	for i, s := range r.Scrips {
		if s.Number == number {
			r.Scrips = append(r.Scrips[:i], r.Scrips[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("scrip %s is not in the vault", number)
}

// AddMovement debits a scrip. It refuses a debit larger than the balance or
// one dated after the scrip has expired.
func (r *Register) AddMovement(number string, m Movement) error {
	for i := range r.Scrips {
		s := &r.Scrips[i]
		if s.Number != number {
			continue
		}
		if err := checkMovement(&m, s.GeneratedOn, r.ScripExpiry(*s)); err != nil {
			return err
		}
		if balance := s.Amount - s.debited(); m.Amount > balance {
			return fmt.Errorf("the scrip has %s left; %s cannot be debited", balance, m.Amount)
		}
		s.Movements = append(s.Movements, m)
		sort.SliceStable(s.Movements, func(a, b int) bool { return s.Movements[a].Date < s.Movements[b].Date })
		return nil
	}
	return fmt.Errorf("scrip %s is not in the vault", number)
}

// DeleteMovement removes the index-th movement of a scrip.
func (r *Register) DeleteMovement(number string, index int) error {
	for i := range r.Scrips {
		s := &r.Scrips[i]
		if s.Number != number {
			continue
		}
		if index < 0 || index >= len(s.Movements) {
			return errors.New("no such movement")
		}
		s.Movements = append(s.Movements[:index], s.Movements[index+1:]...)
		return nil
	}
	return fmt.Errorf("scrip %s is not in the vault", number)
}

// PutSettings validates and replaces the settings.
func (r *Register) PutSettings(s Settings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	r.Settings = s
	return nil
}
