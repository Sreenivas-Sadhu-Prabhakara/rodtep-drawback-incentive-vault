package incentive

import (
	"fmt"
	"sort"
)

// RoDTEP states. RoDTEP is claimed in the shipping bill at export; there is
// no later claim to file, and no window after the LEO in which it lapses.
const (
	ClaimNone        = "none"         // no RoDTEP on this shipment
	ClaimUnconfirmed = "unconfirmed"  // LEO after the notified period: scheme validity not confirmed
	ClaimUnrecorded  = "unrecorded"   // whether RODTEPY was declared is not recorded
	ClaimNotDeclared = "not-declared" // not declared on the shipping bill: no RoDTEP accrues
	ClaimAwaiting    = "awaiting"     // declared, customs scroll not yet generated
	ClaimToCreate    = "to-create"    // scroll generated, e-scrip still to create
	ClaimAutoScrip   = "auto-scrip"   // the year to create it has passed: ICEGATE creates it
	ClaimCredited    = "credited"     // scrip generated
	DrawbackNone     = "none"
	DrawbackBelow    = "below-minimum"
	DrawbackWait     = "pending"
	DrawbackPaid     = "received"
	DrawbackShort    = "short"
	ScripActive      = "active"
	ScripExpiring    = "expiring"
	ScripExpired     = "expired"
	ScripExhausted   = "exhausted"
)

// BillStatus is one shipping bill as of a date.
type BillStatus struct {
	Key      string       `json:"key"`
	Number   string       `json:"number"`
	Port     string       `json:"port"`
	Date     Date         `json:"date"`
	LEODate  Date         `json:"leoDate"`
	Estimate BillEstimate `json:"estimate"`
	ScrollOn Date         `json:"scrollOn"`
	// ClaimDeadline is the last day to create the e-scrip: the scroll date
	// plus ScripCreateMonths. Empty until there is a scroll.
	ClaimDeadline     Date   `json:"claimDeadline"`
	DaysToDeadline    int    `json:"daysToDeadline"`
	ClaimState        string `json:"claimState"`
	ClaimTier         int    `json:"claimTier"`
	ScripNo           string `json:"scripNo"`
	Credited          Paise  `json:"credited"`
	CreditVariance    Paise  `json:"creditVariance"`
	DrawbackState     string `json:"drawbackState"`
	DrawbackReceived  Paise  `json:"drawbackReceived"`
	DrawbackShortfall Paise  `json:"drawbackShortfall"`
}

// ScripStatus is one scrip as of a date.
type ScripStatus struct {
	Number        string   `json:"number"`
	GeneratedOn   Date     `json:"generatedOn"`
	ExpiresOn     Date     `json:"expiresOn"`
	ExpiryTyped   bool     `json:"expiryTyped"`
	Amount        Paise    `json:"amount"`
	Utilised      Paise    `json:"utilised"`
	Transferred   Paise    `json:"transferred"`
	Proceeds      Paise    `json:"proceeds"`
	Realisation   Rate     `json:"realisation"`
	Balance       Paise    `json:"balance"`
	DaysLeft      int      `json:"daysLeft"`
	State         string   `json:"state"`
	Tier          int      `json:"tier"`
	Lapsed        Paise    `json:"lapsed"`
	ShippingBills []string `json:"shippingBills"`
}

// Alert is one thing the owner should act on.
type Alert struct {
	Level   string `json:"level"` // "red" or "amber"
	Kind    string `json:"kind"`
	Ref     string `json:"ref"`
	Due     Date   `json:"due"`
	Days    int    `json:"days"`
	Amount  Paise  `json:"amount"`
	Message string `json:"message"`
}

// Totals are the money the dashboard leads with.
type Totals struct {
	// RoDTEPEstimated is every RoDTEP estimate inside the notified period,
	// declared or not recorded; RoDTEPUnconfirmed those with an LEO after it.
	RoDTEPEstimated   Paise `json:"rodtepEstimated"`
	RoDTEPUnrecorded  Paise `json:"rodtepUnrecorded"`
	RoDTEPNotDeclared Paise `json:"rodtepNotDeclared"`
	RoDTEPAwaiting    Paise `json:"rodtepAwaiting"`
	RoDTEPUnconfirmed Paise `json:"rodtepUnconfirmed"`
	DrawbackPayable   Paise `json:"drawbackPayable"`
	DrawbackPending   Paise `json:"drawbackPending"`
	DrawbackShortfall Paise `json:"drawbackShortfall"`
	ScripBalance      Paise `json:"scripBalance"`
	ScripAtRisk       Paise `json:"scripAtRisk"`
	ScripLapsed       Paise `json:"scripLapsed"`
	SaleDiscount      Paise `json:"saleDiscount"`
}

// Dashboard is the whole vault as of one date.
type Dashboard struct {
	AsOf   Date          `json:"asOf"`
	Totals Totals        `json:"totals"`
	Alerts []Alert       `json:"alerts"`
	Bills  []BillStatus  `json:"bills"`
	Scrips []ScripStatus `json:"scrips"`
}

// tier places daysLeft against the reminder tiers (largest first): 0 when
// outside every tier, else the smallest tier it falls inside.
func tier(daysLeft int, tiers []int) int {
	t := 0
	for _, d := range tiers {
		if daysLeft <= d {
			t = d
		}
	}
	return t
}

// level is red inside the last tier and amber inside any earlier one.
func level(t int, tiers []int) string {
	if len(tiers) > 0 && t == tiers[len(tiers)-1] {
		return "red"
	}
	return "amber"
}

// BillStatusAt works out one shipping bill as of asOf.
func (r *Register) BillStatusAt(b ShippingBill, asOf Date) BillStatus {
	est := EstimateBill(b.Lines, r.Settings)
	st := BillStatus{
		Key: b.Key(), Number: b.Number, Port: b.Port, Date: b.Date, LEODate: b.LEODate,
		Estimate: est, ScripNo: b.RoDTEP.ScripNo, Credited: b.RoDTEP.Credited,
		DrawbackReceived: b.Drawback.Amount,
	}
	st.ScrollOn = b.RoDTEP.ScrollOn
	if !b.RoDTEP.ScrollOn.IsZero() {
		st.ClaimDeadline = b.RoDTEP.ScrollOn.AddMonths(r.Settings.ScripCreateMonths)
		st.DaysToDeadline = asOf.DaysUntil(st.ClaimDeadline)
	}
	c := b.RoDTEP
	switch {
	case c.ScripNo != "":
		st.ClaimState = ClaimCredited
		st.CreditVariance = c.Credited - est.RoDTEP
	case est.RoDTEP == 0 && c.Declared == "" && c.ScrollOn.IsZero():
		st.ClaimState = ClaimNone
	case r.Settings.RoDTEPUnconfirmed(b.Date, b.LEODate):
		st.ClaimState = ClaimUnconfirmed
	case c.Declared == DeclaredNo:
		st.ClaimState = ClaimNotDeclared
	case c.Declared == "" && c.ScrollOn.IsZero():
		st.ClaimState = ClaimUnrecorded
	case c.ScrollOn.IsZero():
		st.ClaimState = ClaimAwaiting
	case st.DaysToDeadline < 0:
		st.ClaimState = ClaimAutoScrip
	default:
		st.ClaimState = ClaimToCreate
		st.ClaimTier = tier(st.DaysToDeadline, r.Settings.Tiers)
	}
	switch {
	case est.Drawback == 0 && b.Drawback.ReceivedOn.IsZero():
		st.DrawbackState = DrawbackNone
	case est.DrawbackBelowMinimum && b.Drawback.ReceivedOn.IsZero():
		st.DrawbackState = DrawbackBelow
	case b.Drawback.ReceivedOn.IsZero():
		st.DrawbackState = DrawbackWait
	case b.Drawback.Amount < est.DrawbackPayable:
		st.DrawbackState = DrawbackShort
		st.DrawbackShortfall = est.DrawbackPayable - b.Drawback.Amount
	default:
		st.DrawbackState = DrawbackPaid
	}
	return st
}

// ScripStatusAt works out one scrip as of asOf.
func (r *Register) ScripStatusAt(s Scrip, asOf Date) ScripStatus {
	st := ScripStatus{
		Number: s.Number, GeneratedOn: s.GeneratedOn, ExpiresOn: r.ScripExpiry(s),
		ExpiryTyped: !s.ExpiresOn.IsZero(), Amount: s.Amount, ShippingBills: s.ShippingBills,
	}
	if st.ShippingBills == nil {
		st.ShippingBills = []string{}
	}
	for _, m := range s.Movements {
		if m.Kind == Transferred {
			st.Transferred += m.Amount
			st.Proceeds += m.Proceeds
		} else {
			st.Utilised += m.Amount
		}
	}
	st.Realisation = RatioOf(st.Proceeds, st.Transferred)
	st.Balance = s.Amount - st.Utilised - st.Transferred
	st.DaysLeft = asOf.DaysUntil(st.ExpiresOn)
	switch {
	case st.Balance <= 0:
		st.State = ScripExhausted
	case st.DaysLeft < 0:
		st.State = ScripExpired
		st.Lapsed = st.Balance
	default:
		st.Tier = tier(st.DaysLeft, r.Settings.Tiers)
		st.State = ScripActive
		if st.Tier > 0 {
			st.State = ScripExpiring
		}
	}
	return st
}

func days(n int) string {
	if n == 1 || n == -1 {
		return "1 day"
	}
	if n < 0 {
		n = -n
	}
	return fmt.Sprintf("%d days", n)
}

// DashboardAt is the whole vault as of asOf: totals, every bill and scrip,
// and the alerts, most urgent first.
func (r *Register) DashboardAt(asOf Date) Dashboard {
	d := Dashboard{AsOf: asOf, Alerts: []Alert{}, Bills: []BillStatus{}, Scrips: []ScripStatus{}}
	tiers := r.Settings.Tiers
	outer := 0
	if len(tiers) > 0 {
		outer = tiers[0]
	}
	t := &d.Totals

	for _, b := range r.Bills {
		st := r.BillStatusAt(b, asOf)
		d.Bills = append(d.Bills, st)
		notified := r.Settings.RoDTEPNotifiedTo
		switch st.ClaimState {
		case ClaimUnconfirmed:
			t.RoDTEPUnconfirmed += st.Estimate.RoDTEP
		case ClaimNotDeclared:
			t.RoDTEPNotDeclared += st.Estimate.RoDTEP
		case ClaimUnrecorded:
			t.RoDTEPEstimated += st.Estimate.RoDTEP
			t.RoDTEPUnrecorded += st.Estimate.RoDTEP
		case ClaimAwaiting, ClaimToCreate, ClaimAutoScrip:
			t.RoDTEPEstimated += st.Estimate.RoDTEP
			t.RoDTEPAwaiting += st.Estimate.RoDTEP
		case ClaimCredited:
			t.RoDTEPEstimated += st.Estimate.RoDTEP
		}
		t.DrawbackPayable += st.Estimate.DrawbackPayable
		if st.LEODate.IsZero() && st.ClaimState != ClaimNone && st.ClaimState != ClaimCredited && st.ClaimState != ClaimUnconfirmed {
			d.Alerts = append(d.Alerts, Alert{
				Level: "amber", Kind: "no-leo", Ref: st.Key, Amount: st.Estimate.RoDTEP,
				Message: fmt.Sprintf("Shipping bill %s has no LEO date. The LEO date decides whether RoDTEP applies at all: it is notified only for an LEO up to %s. Add it from the shipping bill.", st.Key, notified),
			})
		}
		switch st.ClaimState {
		case ClaimUnconfirmed:
			d.Alerts = append(d.Alerts, Alert{
				Level: "amber", Kind: "unconfirmed", Ref: st.Key, Amount: st.Estimate.RoDTEP,
				Message: fmt.Sprintf("Shipping bill %s: scheme validity not confirmed. RoDTEP is notified only for an LEO up to %s, and this one is later, so the estimate is not counted as money due. If DGFT notifies an extension, move the date in Settings.", st.Key, notified),
			})
		case ClaimNotDeclared:
			d.Alerts = append(d.Alerts, Alert{
				Level: "red", Kind: "not-declared", Ref: st.Key, Amount: st.Estimate.RoDTEP,
				Message: fmt.Sprintf("RoDTEP of about %s was not declared on shipping bill %s, so none accrues on it. RoDTEP is claimed only in the shipping bill, item by item, at export: tell your broker to declare RODTEPY on every eligible item of the next one.", st.Estimate.RoDTEP, st.Key),
			})
		case ClaimUnrecorded:
			d.Alerts = append(d.Alerts, Alert{
				Level: "amber", Kind: "unrecorded", Ref: st.Key, Amount: st.Estimate.RoDTEP,
				Message: fmt.Sprintf("Record whether RoDTEP (RODTEPY) was declared on shipping bill %s. It can only be claimed there, at export; if it was not declared, none accrues.", st.Key),
			})
		case ClaimToCreate:
			if st.ClaimTier > 0 {
				d.Alerts = append(d.Alerts, Alert{
					Level: level(st.ClaimTier, tiers), Kind: "create-scrip", Ref: st.Key, Due: st.ClaimDeadline,
					Days: st.DaysToDeadline, Amount: st.Estimate.RoDTEP,
					Message: fmt.Sprintf("RoDTEP of about %s on shipping bill %s is in the scroll but not yet in an e-scrip. Create the scrip on ICEGATE by %s, in %s; after that ICEGATE creates it for you, combined by customs station.", st.Estimate.RoDTEP, st.Key, st.ClaimDeadline, days(st.DaysToDeadline)),
				})
			}
		case ClaimAutoScrip:
			d.Alerts = append(d.Alerts, Alert{
				Level: "amber", Kind: "auto-scrip", Ref: st.Key, Due: st.ClaimDeadline, Days: st.DaysToDeadline, Amount: st.Estimate.RoDTEP,
				Message: fmt.Sprintf("The year to create the e-scrip for shipping bill %s ended on %s. The credit is not lost: ICEGATE creates the scrip itself, combined by customs station. Find it in your electronic duty credit ledger and add it to the scrip ledger here.", st.Key, st.ClaimDeadline),
			})
		}

		switch st.DrawbackState {
		case DrawbackWait:
			t.DrawbackPending += st.Estimate.DrawbackPayable
			if !st.LEODate.IsZero() && st.LEODate.DaysUntil(asOf) > r.Settings.DrawbackFollowUpDays {
				d.Alerts = append(d.Alerts, Alert{
					Level: "amber", Kind: "drawback", Ref: st.Key, Days: st.LEODate.DaysUntil(asOf),
					Amount:  st.Estimate.DrawbackPayable,
					Message: fmt.Sprintf("Drawback of about %s on shipping bill %s is still not credited %s after LEO. Check the shipping bill's drawback status and any query raised on it.", st.Estimate.DrawbackPayable, st.Key, days(st.LEODate.DaysUntil(asOf))),
				})
			}
		case DrawbackShort:
			t.DrawbackShortfall += st.DrawbackShortfall
			d.Alerts = append(d.Alerts, Alert{
				Level: "amber", Kind: "drawback-short", Ref: st.Key, Amount: st.DrawbackShortfall,
				Message: fmt.Sprintf("Drawback credited on shipping bill %s is %s less than estimated. Compare the rate and cap applied with the schedule.", st.Key, st.DrawbackShortfall),
			})
		}
	}

	for _, s := range r.Scrips {
		st := r.ScripStatusAt(s, asOf)
		d.Scrips = append(d.Scrips, st)
		t.SaleDiscount += st.Transferred - st.Proceeds
		switch st.State {
		case ScripExpired:
			t.ScripLapsed += st.Lapsed
			d.Alerts = append(d.Alerts, Alert{
				Level: "red", Kind: "scrip-lapsed", Ref: st.Number, Due: st.ExpiresOn, Days: st.DaysLeft, Amount: st.Lapsed,
				Message: fmt.Sprintf("Scrip %s expired on %s with %s unused. That balance is lost.", st.Number, st.ExpiresOn, st.Lapsed),
			})
		case ScripActive, ScripExpiring:
			t.ScripBalance += st.Balance
			if st.DaysLeft <= outer {
				t.ScripAtRisk += st.Balance
			}
			if st.Tier > 0 {
				d.Alerts = append(d.Alerts, Alert{
					Level: level(st.Tier, tiers), Kind: "scrip", Ref: st.Number, Due: st.ExpiresOn, Days: st.DaysLeft, Amount: st.Balance,
					Message: fmt.Sprintf("Scrip %s has %s left and expires on %s, in %s. Use it against import duty or transfer it before then.", st.Number, st.Balance, st.ExpiresOn, days(st.DaysLeft)),
				})
			}
		}
	}

	for _, st := range r.Settings.Stale() {
		d.Alerts = append(d.Alerts, Alert{Level: "red", Kind: "stale-setting", Ref: st.Field, Days: -1 << 30, Message: st.Message})
	}

	rank := map[string]int{"red": 0, "amber": 1}
	sort.SliceStable(d.Alerts, func(i, j int) bool {
		a, b := d.Alerts[i], d.Alerts[j]
		if rank[a.Level] != rank[b.Level] {
			return rank[a.Level] < rank[b.Level]
		}
		if a.Days != b.Days {
			return a.Days < b.Days
		}
		return a.Amount > b.Amount
	})
	return d
}
