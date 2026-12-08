package incentive

// LineEstimate is the arithmetic for one shipping bill line.
//
// Both RoDTEP (Appendix 4R) and All Industry Rate drawback are published as a
// percentage of FOB value, often with a value cap per unit of quantity. The
// benefit is the smaller of the two: rate × FOB, or cap × quantity.
type LineEstimate struct {
	RoDTEPAdValorem   Paise `json:"rodtepAdValorem"`
	RoDTEPCapAmount   Paise `json:"rodtepCapAmount"`
	RoDTEPCapped      bool  `json:"rodtepCapped"`
	RoDTEP            Paise `json:"rodtep"`
	DrawbackAdValorem Paise `json:"drawbackAdValorem"`
	DrawbackCapAmount Paise `json:"drawbackCapAmount"`
	DrawbackCapped    bool  `json:"drawbackCapped"`
	Drawback          Paise `json:"drawback"`
}

// capped is min(rate × fob, cap × qty), with a zero cap meaning no cap.
func capped(fob Paise, rate Rate, capPerUnit Paise, q Qty) (adValorem, capAmount, benefit Paise, wasCapped bool) {
	adValorem = ApplyRate(fob, rate)
	benefit = adValorem
	if capPerUnit > 0 {
		capAmount = PerUnit(capPerUnit, q)
		if capAmount < adValorem {
			benefit, wasCapped = capAmount, true
		}
	}
	return
}

// EstimateLine works out RoDTEP and drawback for one line.
func EstimateLine(l Line) LineEstimate {
	var e LineEstimate
	e.RoDTEPAdValorem, e.RoDTEPCapAmount, e.RoDTEP, e.RoDTEPCapped = capped(l.FOB, l.RoDTEPRate, l.RoDTEPCap, l.Qty)
	e.DrawbackAdValorem, e.DrawbackCapAmount, e.Drawback, e.DrawbackCapped = capped(l.FOB, l.DrawbackRate, l.DrawbackCap, l.Qty)
	return e
}

// BillEstimate totals a shipping bill.
type BillEstimate struct {
	Lines    []LineEstimate `json:"lines"`
	FOB      Paise          `json:"fob"`
	RoDTEP   Paise          `json:"rodtep"`
	Drawback Paise          `json:"drawback"`
	// DrawbackBelowMinimum is set when the shipment's drawback is under the
	// minimum-drawback threshold in the settings; DrawbackPayable is then
	// nothing.
	DrawbackBelowMinimum bool  `json:"drawbackBelowMinimum"`
	DrawbackPayable      Paise `json:"drawbackPayable"`
	// Total is RoDTEP plus payable drawback.
	Total Paise `json:"total"`
}

// EstimateBill works out every line and the shipment totals.
func EstimateBill(lines []Line, s Settings) BillEstimate {
	out := BillEstimate{Lines: make([]LineEstimate, 0, len(lines))}
	for _, l := range lines {
		e := EstimateLine(l)
		out.Lines = append(out.Lines, e)
		out.FOB += l.FOB
		out.RoDTEP += e.RoDTEP
		out.Drawback += e.Drawback
	}
	out.DrawbackPayable = out.Drawback
	if out.Drawback > 0 && out.Drawback < ApplyRate(out.FOB, s.DrawbackMinRate) && out.Drawback <= s.DrawbackMinAmount {
		out.DrawbackBelowMinimum = true
		out.DrawbackPayable = 0
	}
	out.Total = out.RoDTEP + out.DrawbackPayable
	return out
}
