package incentive

import (
	"fmt"
	"sort"
)

// RoDTEP claim states.
const (
	ClaimNone      = "none"      // no RoDTEP on this shipment
	ClaimNoLEO     = "no-leo"    // cannot place the window without the LEO date
	ClaimOpen      = "unclaimed" // window still open
	ClaimLapsed    = "lapsed"    // window closed with no claim
	ClaimFiled     = "claimed"   // filed, scrip not yet generated
	ClaimCredited  = "credited"  // scrip generated
	DrawbackNone   = "none"
	DrawbackBelow  = "below-minimum"
	DrawbackWait   = "pending"
	DrawbackPaid   = "received"
	DrawbackShort  = "short"
	ScripActive    = "active"
	ScripExpiring  = "expiring"
	ScripExpired   = "expired"
	ScripExhausted = "exhausted"
)

// BillStatus is one shipping bill as of a date.
type BillStatus struct {
	Key               string       `json:"key"`
	Number            string       `json:"number"`
	Port              string       `json:"port"`
	Date              Date         `json:"date"`
	LEODate           Date         `json:"leoDate"`
	Estimate          BillEstimate `json:"estimate"`
	ClaimDeadline     Date         `json:"claimDeadline"`
	DaysToDeadline    int          `json:"daysToDeadline"`
	ClaimState        string       `json:"claimState"`
	ClaimTier         int          `json:"claimTier"`
	ScripNo           string       `json:"scripNo"`
	Credited          Paise        `json:"credited"`
	CreditVariance    Paise        `json:"creditVariance"`
	DrawbackState     string       `json:"drawbackState"`
	DrawbackReceived  Paise        `json:"drawbackReceived"`
	DrawbackShortfall Paise        `json:"drawbackShortfall"`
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
	RoDTEPEstimated   Paise `json:"rodtepEstimated"`
	RoDTEPUnclaimed   Paise `json:"rodtepUnclaimed"`
	RoDTEPLapsed      Paise `json:"rodtepLapsed"`
	RoDTEPAwaiting    Paise `json:"rodtepAwaiting"`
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
	if !b.LEODate.IsZero() {
		st.ClaimDeadline = b.LEODate.AddDays(r.Settings.ClaimWindowDays)
		st.DaysToDeadline = asOf.DaysUntil(st.ClaimDeadline)
	}
	switch {
	case est.RoDTEP == 0 && b.RoDTEP.ClaimedOn.IsZero():
		st.ClaimState = ClaimNone
	case b.RoDTEP.ScripNo != "":
		st.ClaimState = ClaimCredited
		st.CreditVariance = b.RoDTEP.Credited - est.RoDTEP
	case !b.RoDTEP.ClaimedOn.IsZero():
		st.ClaimState = ClaimFiled
	case b.LEODate.IsZero():
		st.ClaimState = ClaimNoLEO
	case st.DaysToDeadline < 0:
		st.ClaimState = ClaimLapsed
	default:
		st.ClaimState = ClaimOpen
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
		t.RoDTEPEstimated += st.Estimate.RoDTEP
		t.DrawbackPayable += st.Estimate.DrawbackPayable
		switch st.ClaimState {
		case ClaimOpen, ClaimNoLEO:
			t.RoDTEPUnclaimed += st.Estimate.RoDTEP
		case ClaimLapsed:
			t.RoDTEPLapsed += st.Estimate.RoDTEP
		case ClaimFiled:
			t.RoDTEPAwaiting += st.Estimate.RoDTEP
		}
		switch st.ClaimState {
		case ClaimOpen:
			if st.ClaimTier > 0 {
				d.Alerts = append(d.Alerts, Alert{
					Level: level(st.ClaimTier, tiers), Kind: "claim", Ref: st.Key, Due: st.ClaimDeadline,
					Days: st.DaysToDeadline, Amount: st.Estimate.RoDTEP,
					Message: fmt.Sprintf("RoDTEP of about %s on shipping bill %s is not claimed; the claim window closes on %s, in %s.", st.Estimate.RoDTEP, st.Key, st.ClaimDeadline, days(st.DaysToDeadline)),
				})
			}
		case ClaimNoLEO:
			d.Alerts = append(d.Alerts, Alert{
				Level: "amber", Kind: "claim", Ref: st.Key, Amount: st.Estimate.RoDTEP,
				Message: fmt.Sprintf("Shipping bill %s has no LEO date, so its RoDTEP claim window cannot be tracked. Add the LEO date from the shipping bill.", st.Key),
			})
		case ClaimLapsed:
			d.Alerts = append(d.Alerts, Alert{
				Level: "red", Kind: "claim-lapsed", Ref: st.Key, Due: st.ClaimDeadline,
				Days: st.DaysToDeadline, Amount: st.Estimate.RoDTEP,
				Message: fmt.Sprintf("The RoDTEP claim window on shipping bill %s closed on %s, %s ago, with about %s unclaimed. Check whether a late claim is still allowed.", st.Key, st.ClaimDeadline, days(st.DaysToDeadline), st.Estimate.RoDTEP),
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
