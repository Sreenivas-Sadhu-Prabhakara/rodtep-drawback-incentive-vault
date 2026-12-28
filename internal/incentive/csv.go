package incentive

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
)

// cell guards a text value against spreadsheet formula injection: a cell that
// begins with = + - or @ is opened as a formula by most spreadsheets.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// WriteBillsCSV writes one row per shipping bill line, with its estimate and
// the bill's claim state as of asOf.
func (r *Register) WriteBillsCSV(w io.Writer, asOf Date) error {
	out := csv.NewWriter(w)
	_ = out.Write([]string{
		"port", "shipping_bill", "sb_date", "leo_date", "line", "tariff_item", "description",
		"qty", "unit", "fob_inr", "rodtep_rate_pct", "rodtep_cap_per_unit_inr", "rodtep_inr",
		"drawback_rate_pct", "drawback_cap_per_unit_inr", "drawback_inr",
		"rodtep_declared", "scroll_on", "create_scrip_by", "rodtep_state", "scrip_no", "drawback_state",
	})
	for _, b := range r.Bills {
		st := r.BillStatusAt(b, asOf)
		for i, l := range b.Lines {
			e := st.Estimate.Lines[i]
			_ = out.Write([]string{
				cell(b.Port), cell(b.Number), string(b.Date), string(b.LEODate), strconv.Itoa(i + 1),
				l.Tariff, cell(l.Description), l.Qty.String(), cell(l.Unit), l.FOB.Decimal(),
				l.RoDTEPRate.String(), l.RoDTEPCap.Decimal(), e.RoDTEP.Decimal(),
				l.DrawbackRate.String(), l.DrawbackCap.Decimal(), e.Drawback.Decimal(),
				b.RoDTEP.Declared, string(b.RoDTEP.ScrollOn), string(st.ClaimDeadline), st.ClaimState, cell(b.RoDTEP.ScripNo), st.DrawbackState,
			})
		}
	}
	out.Flush()
	return out.Error()
}

// WriteScripsCSV writes one row per scrip with its balance as of asOf.
func (r *Register) WriteScripsCSV(w io.Writer, asOf Date) error {
	out := csv.NewWriter(w)
	_ = out.Write([]string{
		"scrip_no", "generated_on", "expires_on", "amount_inr", "utilised_inr", "transferred_inr",
		"sale_proceeds_inr", "balance_inr", "days_left", "state", "lapsed_inr", "shipping_bills",
	})
	for _, s := range r.Scrips {
		st := r.ScripStatusAt(s, asOf)
		_ = out.Write([]string{
			cell(st.Number), string(st.GeneratedOn), string(st.ExpiresOn), st.Amount.Decimal(),
			st.Utilised.Decimal(), st.Transferred.Decimal(), st.Proceeds.Decimal(), st.Balance.Decimal(),
			strconv.Itoa(st.DaysLeft), st.State, st.Lapsed.Decimal(), cell(strings.Join(st.ShippingBills, " ")),
		})
	}
	out.Flush()
	return out.Error()
}
