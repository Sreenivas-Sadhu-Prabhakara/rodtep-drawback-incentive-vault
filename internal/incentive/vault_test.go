package incentive

import (
	"bytes"
	"strings"
	"testing"
)

// worked is the worked example in the README and on the explainer page. The
// rates are illustrative, not taken from Appendix 4R or the drawback schedule.
func worked() ShippingBill {
	return ShippingBill{
		Number: "1234567", Port: "innsa1", Date: "2026-03-10", LEODate: "2026-03-12",
		Lines: []Line{
			{Tariff: "6203 4200", Description: "Cotton trousers", Qty: 1_200_000, Unit: "PCS", FOB: 84_000_000,
				RoDTEPRate: 4300, RoDTEPCap: 3000, DrawbackRate: 1500},
			{Tariff: "62052000", Description: "Cotton shirts", Qty: 400_000, Unit: "PCS", FOB: 16_000_000,
				RoDTEPRate: 900, DrawbackRate: 150},
		},
	}
}

func TestEstimateWorkedExample(t *testing.T) {
	e := EstimateBill(worked().Lines, DefaultSettings())
	l := e.Lines[0]
	if l.RoDTEPAdValorem != 3_612_000 || l.RoDTEPCapAmount != 3_600_000 || !l.RoDTEPCapped || l.RoDTEP != 3_600_000 {
		t.Errorf("line 1 RoDTEP %+v", l)
	}
	if l.Drawback != 1_260_000 || l.DrawbackCapped {
		t.Errorf("line 1 drawback %+v", l)
	}
	if e.Lines[1].RoDTEP != 144_000 || e.Lines[1].Drawback != 24_000 {
		t.Errorf("line 2 %+v", e.Lines[1])
	}
	if e.FOB != 100_000_000 || e.RoDTEP != 3_744_000 || e.Drawback != 1_284_000 {
		t.Errorf("totals %+v", e)
	}
	if e.DrawbackBelowMinimum || e.DrawbackPayable != 1_284_000 || e.Total != 5_028_000 {
		t.Errorf("payable %+v", e)
	}
}

func TestCapNotBindingWhenHigher(t *testing.T) {
	e := EstimateLine(Line{FOB: 10_000_000, Qty: 1000_000, RoDTEPRate: 2000, RoDTEPCap: 50_000})
	if e.RoDTEPCapped || e.RoDTEP != 200_000 || e.RoDTEPCapAmount != 50_000_000 {
		t.Errorf("%+v", e)
	}
}

func TestDrawbackMinimum(t *testing.T) {
	s := DefaultSettings()
	// ₹400 on ₹1,00,000 FOB: under 1% and not over ₹500 → not payable.
	e := EstimateBill([]Line{{FOB: 10_000_000, DrawbackRate: 400}}, s)
	if !e.DrawbackBelowMinimum || e.DrawbackPayable != 0 || e.Drawback != 40_000 {
		t.Errorf("below minimum %+v", e)
	}
	// ₹600 on ₹2,00,000: under 1% but over ₹500 → payable.
	e = EstimateBill([]Line{{FOB: 20_000_000, DrawbackRate: 300}}, s)
	if e.DrawbackBelowMinimum || e.DrawbackPayable != 60_000 {
		t.Errorf("over amount %+v", e)
	}
	// ₹100 on ₹10,000: exactly 1% → payable.
	e = EstimateBill([]Line{{FOB: 1_000_000, DrawbackRate: 1000}}, s)
	if e.DrawbackBelowMinimum {
		t.Errorf("at 1%% %+v", e)
	}
	// no drawback at all is not "below minimum"
	e = EstimateBill([]Line{{FOB: 1_000_000}}, s)
	if e.DrawbackBelowMinimum {
		t.Error("zero drawback flagged")
	}
}

func TestBillValidation(t *testing.T) {
	r := New()
	b := worked()
	if err := r.PutBill(b, ""); err != nil {
		t.Fatal(err)
	}
	if r.Bills[0].Port != "INNSA1" || r.Bills[0].Lines[0].Tariff != "62034200" {
		t.Errorf("not tidied: %+v", r.Bills[0])
	}
	if err := r.PutBill(worked(), ""); err == nil || !strings.Contains(err.Error(), "already") {
		t.Errorf("duplicate accepted: %v", err)
	}
	bad := []func(*ShippingBill){
		func(b *ShippingBill) { b.Number = "" },
		func(b *ShippingBill) { b.Port = "" },
		func(b *ShippingBill) { b.Date = "10/03/2026" },
		func(b *ShippingBill) { b.LEODate = "2026-03-01" },
		func(b *ShippingBill) { b.Lines = nil },
		func(b *ShippingBill) { b.Lines[0].Tariff = "6203" },
		func(b *ShippingBill) { b.Lines[0].FOB = 0 },
		func(b *ShippingBill) { b.Lines[0].Qty = 0 },
		func(b *ShippingBill) { b.RoDTEP.Declared, b.RoDTEP.ScripNo = DeclaredNo, "X1" },
		func(b *ShippingBill) { b.RoDTEP.ScrollOn = "2026-03-01" }, // before the shipping bill
		func(b *ShippingBill) { b.Drawback.Amount = 100 },
	}
	for i, f := range bad {
		x := worked()
		x.Number = "999"
		f(&x)
		if err := r.PutBill(x, ""); err == nil {
			t.Errorf("bad bill %d accepted", i)
		}
	}
	// edit in place, including changing the key
	b = r.Bills[0]
	b.Number = "7654321"
	if err := r.PutBill(b, "INNSA1/1234567"); err != nil || len(r.Bills) != 1 || r.Bills[0].Number != "7654321" {
		t.Fatalf("edit: %v %+v", err, r.Bills)
	}
	if err := r.PutBill(b, "INNSA1/nope"); err == nil {
		t.Error("edit of a missing bill accepted")
	}
	if err := r.DeleteBill("INNSA1/7654321"); err != nil || len(r.Bills) != 0 {
		t.Fatal(err)
	}
	if err := r.DeleteBill("INNSA1/7654321"); err == nil {
		t.Error("double delete accepted")
	}
}

func TestRoDTEPStates(t *testing.T) {
	r := New()
	b := worked() // SB 10 March 2026, LEO 12 March 2026
	if err := r.PutBill(b, ""); err != nil {
		t.Fatal(err)
	}
	b = r.Bills[0]

	// Nothing recorded: the tool asks, and never calls the money lapsed,
	// however long after the LEO it is.
	for _, asOf := range []Date{"2026-06-01", "2027-03-13", "2029-01-01"} {
		if st := r.BillStatusAt(b, asOf); st.ClaimState != ClaimUnrecorded {
			t.Fatalf("%s: %+v", asOf, st)
		}
	}
	b.RoDTEP.Declared = DeclaredNo
	if st := r.BillStatusAt(b, "2026-06-01"); st.ClaimState != ClaimNotDeclared {
		t.Fatalf("not declared %+v", st)
	}
	b.RoDTEP.Declared = DeclaredYes
	if st := r.BillStatusAt(b, "2026-06-01"); st.ClaimState != ClaimAwaiting || !st.ClaimDeadline.IsZero() {
		t.Fatalf("awaiting scroll %+v", st)
	}

	// Scroll 20 April 2026: one year to create the scrip, to 20 April 2027.
	b.RoDTEP.ScrollOn = "2026-04-20"
	st := r.BillStatusAt(b, "2026-06-01")
	if st.ClaimDeadline != "2027-04-20" || st.ClaimState != ClaimToCreate || st.ClaimTier != 0 {
		t.Fatalf("to create %+v", st)
	}
	if st = r.BillStatusAt(b, "2027-03-12"); st.ClaimTier != 60 || st.DaysToDeadline != 39 {
		t.Fatalf("60 tier %+v", st)
	}
	if st = r.BillStatusAt(b, "2027-04-20"); st.ClaimState != ClaimToCreate || st.ClaimTier != 7 || st.DaysToDeadline != 0 {
		t.Fatalf("last day %+v", st)
	}
	// The day after, ICEGATE creates the scrip itself: not lapsed.
	if st = r.BillStatusAt(b, "2027-04-21"); st.ClaimState != ClaimAutoScrip {
		t.Fatalf("auto scrip %+v", st)
	}
	b.RoDTEP.ClaimedOn = "2026-04-01" // an earlier version's field: decides nothing
	if st = r.BillStatusAt(b, "2026-06-01"); st.ClaimState != ClaimToCreate {
		t.Fatalf("old claimedOn changed the state %+v", st)
	}
	b.RoDTEP.ScripNo = "S-1"
	b.RoDTEP.Credited = 3_700_000
	if st = r.BillStatusAt(b, "2027-06-01"); st.ClaimState != ClaimCredited || st.CreditVariance != -44_000 {
		t.Fatalf("credited %+v", st)
	}

	// A bill saved by an earlier version: claimedOn and a scrip, no declared
	// field. It opens, validates and counts as credited, at the same value.
	old := worked()
	old.RoDTEP = RoDTEPClaim{ClaimedOn: "2026-04-01", ScripNo: "S-9", Credited: 3_744_000}
	if err := old.Validate(); err != nil {
		t.Fatalf("an old record no longer validates: %v", err)
	}
	if st := r.BillStatusAt(old, "2026-06-01"); st.ClaimState != ClaimCredited || st.Estimate.RoDTEP != 3_744_000 {
		t.Fatalf("old record %+v", st)
	}

	// A scroll or scrip on a bill marked not declared is refused.
	bad := worked()
	bad.RoDTEP = RoDTEPClaim{Declared: DeclaredNo, ScrollOn: "2026-04-20"}
	if err := bad.Validate(); err == nil {
		t.Error("a scroll on an undeclared bill was accepted")
	}
	bad.RoDTEP = RoDTEPClaim{Declared: "maybe"}
	if err := bad.Validate(); err == nil {
		t.Error("an unknown declared value was accepted")
	}

	// drawback: pending, short, received
	if st.DrawbackState != DrawbackWait {
		t.Fatalf("drawback pending %+v", st)
	}
	b.Drawback = DrawbackReceipt{ReceivedOn: "2026-04-10", Amount: 1_200_000}
	if st = r.BillStatusAt(b, "2026-06-01"); st.DrawbackState != DrawbackShort || st.DrawbackShortfall != 84_000 {
		t.Fatalf("drawback short %+v", st)
	}
	b.Drawback.Amount = 1_284_000
	if st = r.BillStatusAt(b, "2026-06-01"); st.DrawbackState != DrawbackPaid {
		t.Fatalf("drawback paid %+v", st)
	}
}

func TestScripLedger(t *testing.T) {
	r := New()
	s := Scrip{Number: "2026RD0001", GeneratedOn: "2026-01-31", Amount: 10_000_000}
	if err := r.PutScrip(s, ""); err != nil {
		t.Fatal(err)
	}
	// created 31 Jan 2026 + two years → 31 Jan 2028
	if got := r.ScripExpiry(r.Scrips[0]); got != "2028-01-31" {
		t.Fatalf("expiry %s", got)
	}
	if err := r.AddMovement(s.Number, Movement{Date: "2026-03-01", Kind: Utilised, Amount: 2_500_000, Ref: "BE 7788990"}); err != nil {
		t.Fatal(err)
	}
	if err := r.AddMovement(s.Number, Movement{Date: "2026-05-01", Kind: Transferred, Amount: 5_000_000, Proceeds: 4_825_000, Ref: "IEC 0123456789"}); err != nil {
		t.Fatal(err)
	}
	refused := []Movement{
		{Date: "2026-06-01", Kind: Utilised, Amount: 2_500_001},            // over balance
		{Date: "2028-02-01", Kind: Utilised, Amount: 100},                  // after expiry
		{Date: "2026-01-01", Kind: Utilised, Amount: 100},                  // before generation
		{Date: "2026-06-01", Kind: "sold", Amount: 100},                    // bad kind
		{Date: "2026-06-01", Kind: Utilised, Amount: 100, Proceeds: 1},     // proceeds on use
		{Date: "2026-06-01", Kind: Transferred, Amount: 0},                 // nothing
		{Date: "2026-06-01", Kind: Transferred, Amount: 100, Proceeds: -1}, // negative
		{Date: "", Kind: Transferred, Amount: 100},                         // no date
	}
	for i, m := range refused {
		if err := r.AddMovement(s.Number, m); err == nil {
			t.Errorf("movement %d accepted", i)
		}
	}
	if err := r.AddMovement("nope", Movement{Date: "2026-06-01", Kind: Utilised, Amount: 1}); err == nil {
		t.Error("missing scrip accepted")
	}

	st := r.ScripStatusAt(r.Scrips[0], "2026-06-01")
	if st.Balance != 2_500_000 || st.Utilised != 2_500_000 || st.Transferred != 5_000_000 || st.Realisation != 96_500 {
		t.Fatalf("status %+v", st)
	}
	if st.State != ScripActive || st.DaysLeft != 609 {
		t.Fatalf("active %+v", st)
	}
	// In its second year the scrip is still good: a debit is accepted.
	if st = r.ScripStatusAt(r.Scrips[0], "2027-06-01"); st.State != ScripActive {
		t.Fatalf("second year %+v", st)
	}
	if st = r.ScripStatusAt(r.Scrips[0], "2028-01-25"); st.State != ScripExpiring || st.Tier != 7 {
		t.Fatalf("expiring %+v", st)
	}
	if st = r.ScripStatusAt(r.Scrips[0], "2028-02-01"); st.State != ScripExpired || st.Lapsed != 2_500_000 {
		t.Fatalf("expired %+v", st)
	}

	// editing the scrip without movements keeps them
	edit := Scrip{Number: s.Number, GeneratedOn: s.GeneratedOn, Amount: 10_000_000, ExpiresOn: "2027-01-30"}
	if err := r.PutScrip(edit, s.Number); err != nil || len(r.Scrips[0].Movements) != 2 {
		t.Fatalf("edit: %v %+v", err, r.Scrips[0])
	}
	// cutting the amount below what is already debited is refused
	edit.Amount = 1_000_000
	if err := r.PutScrip(edit, s.Number); err == nil {
		t.Error("amount below debits accepted")
	}
	// an expiry typed from ICEGATE wins over the computed one
	if got := r.ScripExpiry(r.Scrips[0]); got != "2027-01-30" {
		t.Fatalf("typed expiry %s", got)
	}
	if err := r.DeleteMovement(s.Number, 1); err != nil || len(r.Scrips[0].Movements) != 1 {
		t.Fatal(err)
	}
	if err := r.DeleteMovement(s.Number, 5); err == nil {
		t.Error("bad index accepted")
	}
	if err := r.PutScrip(Scrip{Number: s.Number, GeneratedOn: "2026-01-01", Amount: 1}, ""); err == nil {
		t.Error("duplicate scrip accepted")
	}
	if err := r.PutScrip(Scrip{Number: "X", GeneratedOn: "2026-02-01", ExpiresOn: "2026-01-01", Amount: 1}, ""); err == nil {
		t.Error("expiry before generation accepted")
	}
	if err := r.DeleteScrip(s.Number); err != nil || len(r.Scrips) != 0 {
		t.Fatal(err)
	}
	// exhausted scrip
	full := Scrip{Number: "F", GeneratedOn: "2026-01-01", Amount: 100, Movements: []Movement{{Date: "2026-02-01", Kind: Utilised, Amount: 100}}}
	if err := r.PutScrip(full, ""); err != nil {
		t.Fatal(err)
	}
	if st := r.ScripStatusAt(r.Scrips[0], "2030-01-01"); st.State != ScripExhausted || st.Lapsed != 0 {
		t.Fatalf("exhausted %+v", st)
	}
}

func TestAddMonthsClamps(t *testing.T) {
	cases := map[[2]string]string{
		{"2026-01-31", "1"}:  "2026-02-28",
		{"2028-01-31", "1"}:  "2028-02-29",
		{"2027-02-28", "12"}: "2028-02-28",
		{"2026-08-31", "18"}: "2028-02-29",
		{"2026-12-15", "1"}:  "2027-01-15",
	}
	for in, want := range cases {
		n := map[string]int{"1": 1, "12": 12, "18": 18}[in[1]]
		if got := Date(in[0]).AddMonths(n); string(got) != want {
			t.Errorf("%s + %d months = %s, want %s", in[0], n, got, want)
		}
	}
}

func TestSettingsValidation(t *testing.T) {
	r := New()
	s := DefaultSettings()
	s.Tiers = []int{7, 90, 30}
	if err := r.PutSettings(s); err != nil || r.Settings.Tiers[0] != 90 || r.Settings.Tiers[2] != 7 {
		t.Fatalf("%v %v", err, r.Settings.Tiers)
	}
	for _, bad := range []func(*Settings){
		func(s *Settings) { s.ScripCreateMonths = 0 },
		func(s *Settings) { s.RoDTEPNotifiedTo = "" },
		func(s *Settings) { s.RoDTEPNotifiedTo = "31-12-2026" },
		func(s *Settings) { s.ScripValidityMonths = 0 },
		func(s *Settings) { s.Tiers = nil },
		func(s *Settings) { s.Tiers = []int{30, 30} },
		func(s *Settings) { s.Tiers = []int{0} },
		func(s *Settings) { s.DrawbackFollowUpDays = -1 },
	} {
		x := DefaultSettings()
		bad(&x)
		if err := r.PutSettings(x); err == nil {
			t.Errorf("bad settings accepted: %+v", x)
		}
	}
	// a register loaded with nothing set gets the defaults
	empty := &Register{}
	empty.Normalise()
	if empty.Settings.ScripValidityMonths != 24 || empty.Settings.ScripCreateMonths != 12 || empty.Settings.RoDTEPNotifiedTo != "2026-12-31" || len(empty.Settings.Tiers) != 3 || empty.Bills == nil || empty.Scrips == nil {
		t.Errorf("normalise %+v", empty)
	}
}

func TestDashboard(t *testing.T) {
	r := New()
	toCreate := worked() // declared, scroll 20 April 2026: create by 20 April 2027
	toCreate.RoDTEP = RoDTEPClaim{Declared: DeclaredYes, ScrollOn: "2026-04-20"}
	notDeclared := worked()
	notDeclared.Number = "1000001"
	notDeclared.RoDTEP.Declared = DeclaredNo
	noLEO := worked() // nothing recorded, no LEO date
	noLEO.Number, noLEO.LEODate = "1000002", ""
	noLEO.Drawback = DrawbackReceipt{ReceivedOn: "2026-04-01", Amount: 1_000_000} // short by 2,84,000 paise
	late := worked()                                                              // LEO after the notified period
	late.Number, late.Date, late.LEODate = "1000003", "2026-12-31", "2027-01-01"
	late.RoDTEP.Declared = DeclaredYes
	for _, b := range []ShippingBill{toCreate, notDeclared, noLEO, late} {
		if err := r.PutBill(b, ""); err != nil {
			t.Fatal(err)
		}
	}
	scrips := []Scrip{
		{Number: "SOON", GeneratedOn: "2025-01-10", Amount: 500_000}, // expires 2027-01-10
		{Number: "GONE", GeneratedOn: "2024-06-01", Amount: 300_000}, // expired 2026-06-01
		{Number: "LATER", GeneratedOn: "2026-11-01", Amount: 1_000_000, // expires 2028-11-01
			Movements: []Movement{{Date: "2026-11-20", Kind: Transferred, Amount: 400_000, Proceeds: 388_000}}},
	}
	for _, s := range scrips {
		if err := r.PutScrip(s, ""); err != nil {
			t.Fatal(err)
		}
	}

	d := r.DashboardAt("2026-12-08")
	tt := d.Totals
	if tt.RoDTEPEstimated != 2*3_744_000 || tt.RoDTEPAwaiting != 3_744_000 || tt.RoDTEPUnrecorded != 3_744_000 ||
		tt.RoDTEPNotDeclared != 3_744_000 || tt.RoDTEPUnconfirmed != 3_744_000 {
		t.Errorf("rodtep totals %+v", tt)
	}
	if tt.DrawbackPending != 3*1_284_000 || tt.DrawbackShortfall != 284_000 {
		t.Errorf("drawback totals %+v", tt)
	}
	if tt.ScripBalance != 500_000+600_000 || tt.ScripAtRisk != 500_000 || tt.ScripLapsed != 300_000 || tt.SaleDiscount != 12_000 {
		t.Errorf("scrip totals %+v", tt)
	}

	kinds := map[string]int{}
	for _, a := range d.Alerts {
		kinds[a.Kind]++
	}
	// SOON has 33 days left: inside the 60-day tier → amber scrip alert.
	want := map[string]int{"not-declared": 1, "unrecorded": 1, "no-leo": 1, "unconfirmed": 1, "drawback": 2,
		"drawback-short": 1, "scrip-lapsed": 1, "scrip": 1, "create-scrip": 0, "claim-lapsed": 0, "stale-setting": 0}
	for k, n := range want {
		if kinds[k] != n {
			t.Errorf("alerts of kind %s: %d, want %d (%+v)", k, kinds[k], n, d.Alerts)
		}
	}
	if d.Alerts[0].Level != "red" || d.Alerts[len(d.Alerts)-1].Level != "amber" {
		t.Errorf("red first: %+v", d.Alerts)
	}
	for _, a := range d.Alerts {
		if a.Kind == "scrip" && (a.Level != "amber" || !strings.Contains(a.Message, "₹5,000.00")) {
			t.Errorf("scrip alert %+v", a)
		}
		if strings.Contains(a.Message, "claim window") {
			t.Errorf("an alert still speaks of a claim window: %+v", a)
		}
	}
}

func TestRoDTEPNotifiedPeriodIsDecidedByTheLEODate(t *testing.T) {
	s := DefaultSettings()
	cases := []struct {
		sb, leo Date
		want    bool
	}{
		{"2026-12-30", "2026-12-31", false}, // last notified day
		{"2026-12-31", "2027-01-01", true},  // first day after: the LEO decides, not the bill date
		{"2027-01-02", "", true},            // no LEO, but the bill is already later
		{"2026-12-31", "", false},           // no LEO and a bill inside: the tool asks for the LEO
	}
	for _, c := range cases {
		if got := s.RoDTEPUnconfirmed(c.sb, c.leo); got != c.want {
			t.Errorf("SB %s LEO %s: unconfirmed %v, want %v", c.sb, c.leo, got, c.want)
		}
	}
	// When DGFT notifies an extension the owner moves the date.
	s.RoDTEPNotifiedTo = "2027-03-31"
	if s.RoDTEPUnconfirmed("2027-01-01", "2027-01-01") {
		t.Error("the moved notified date is not followed")
	}
	// A bill with a scrip is credited, whatever the date.
	r := New()
	b := worked()
	b.Date, b.LEODate = "2027-01-05", "2027-01-05"
	if st := r.BillStatusAt(b, "2027-02-01"); st.ClaimState != ClaimUnconfirmed {
		t.Errorf("a 2027 LEO should be unconfirmed: %+v", st)
	}
	b.RoDTEP = RoDTEPClaim{Declared: DeclaredYes, ScripNo: "S-27", Credited: 100}
	if st := r.BillStatusAt(b, "2027-02-01"); st.ClaimState != ClaimCredited {
		t.Errorf("a scrip that exists is credited: %+v", st)
	}
}

func TestScripValidityByCreationDate(t *testing.T) {
	r := New()
	if got := r.ScripExpiry(Scrip{GeneratedOn: "2022-09-14"}); got != "2023-09-14" {
		t.Errorf("a scrip created the day before Notification 79/2022 keeps one year: %s", got)
	}
	if got := r.ScripExpiry(Scrip{GeneratedOn: "2022-09-15"}); got != "2024-09-15" {
		t.Errorf("a scrip created on 15 September 2022 gets two years: %s", got)
	}
	if got := r.ScripExpiry(Scrip{GeneratedOn: "2026-01-31", ExpiresOn: "2027-12-31"}); got != "2027-12-31" {
		t.Errorf("a typed ICEGATE expiry must win: %s", got)
	}
}

func TestASavedOldDefaultIsReportedNotChanged(t *testing.T) {
	r := New()
	r.Settings.ScripValidityMonths = 12 // typed in this version: kept, and flagged
	r.Normalise()
	if r.Settings.ScripValidityMonths != 12 {
		t.Fatalf("the saved figure was changed silently to %d", r.Settings.ScripValidityMonths)
	}
	stale := r.Settings.Stale()
	if len(stale) != 1 || stale[0].Field != "scripValidityMonths" || stale[0].Current != 24 || !strings.Contains(stale[0].Message, "15 September 2022") {
		t.Fatalf("stale %+v", stale)
	}
	d := r.DashboardAt("2026-12-29")
	if len(d.Alerts) == 0 || d.Alerts[0].Kind != "stale-setting" || d.Alerts[0].Level != "red" {
		t.Fatalf("the stale setting is not the first alert: %+v", d.Alerts)
	}
	// The owner takes the current figure with one save.
	s := r.Settings
	s.ScripValidityMonths = stale[0].Current
	if err := r.PutSettings(s); err != nil || len(r.Settings.Stale()) != 0 {
		t.Fatalf("taking the current figure: %v %+v", err, r.Settings)
	}
}

func TestCSV(t *testing.T) {
	r := New()
	b := worked()
	b.Lines[0].Description = "=HYPERLINK(\"x\")"
	if err := r.PutBill(b, ""); err != nil {
		t.Fatal(err)
	}
	if err := r.PutScrip(Scrip{Number: "S1", GeneratedOn: "2026-01-01", Amount: 100_000, ShippingBills: []string{"INNSA1/1234567"}}, ""); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := r.WriteBillsCSV(&buf, "2026-12-08"); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.Count(out, "\n") != 3 || !strings.Contains(out, "'=HYPERLINK") || !strings.Contains(out, ",36000.00,") {
		t.Errorf("bills csv:\n%s", out)
	}
	buf.Reset()
	if err := r.WriteScripsCSV(&buf, "2026-12-08"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "S1,2026-01-01,2028-01-01,1000.00") {
		t.Errorf("scrips csv:\n%s", buf.String())
	}
}
