// Package incentive is the pure logic of the vault: estimating RoDTEP and duty
// drawback on a shipping bill, tracking RoDTEP from the shipping-bill declaration
// through the scroll to the e-scrip, and keeping a
// ledger of RoDTEP e-scrips so that no balance is allowed to expire unused.
//
// Every amount of money is held as an integer number of paise and every rate
// as an integer number of thousandths of a percent. Nothing in this package
// does currency arithmetic in binary floating point.
package incentive

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// Paise is an amount of Indian rupees, in paise. In JSON it is written as a
// plain decimal string of rupees ("1234.50") so that no client ever needs to
// do money arithmetic in floating point to read or write it.
type Paise int64

// Rate is a percentage in thousandths of a percent: 4.3% is 4300 and 0.15% is
// 150. Appendix 4R and the drawback schedule publish rates to at most two
// decimal places, so three leaves room.
type Rate int64

// Qty is a quantity in thousandths of a unit (kilograms, pieces, litres...).
type Qty int64

const (
	ratePlaces = 3
	qtyPlaces  = 3
	// RateHundredPercent is 100% as a Rate.
	RateHundredPercent Rate = 100_000
)

// parseFixed reads a non-negative decimal with at most places fractional
// digits and returns it scaled by 10^places. Indian-style grouping commas and
// surrounding spaces are tolerated; a leading ₹ or "Rs" is stripped.
func parseFixed(s string, places int) (int64, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "₹")
	s = strings.TrimPrefix(s, "Rs.")
	s = strings.TrimPrefix(s, "Rs")
	s = strings.TrimSuffix(s, "%")
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	if s == "" {
		return 0, nil
	}
	if strings.HasPrefix(s, "-") {
		return 0, errors.New("must not be negative")
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if whole == "" && (!hasDot || frac == "") {
		return 0, fmt.Errorf("%q is not a number", s)
	}
	if len(frac) > places {
		return 0, fmt.Errorf("%q has more than %d decimal places", s, places)
	}
	var v int64
	for _, c := range whole + frac + strings.Repeat("0", places-len(frac)) {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("%q is not a number", s)
		}
		if v > (1<<62)/10 {
			return 0, fmt.Errorf("%q is too large", s)
		}
		v = v*10 + int64(c-'0')
	}
	return v, nil
}

func formatFixed(v int64, places int, trim bool) string {
	neg := v < 0
	if neg {
		v = -v
	}
	scale := int64(1)
	for i := 0; i < places; i++ {
		scale *= 10
	}
	s := fmt.Sprintf("%d", v/scale)
	if places > 0 {
		frac := fmt.Sprintf("%0*d", places, v%scale)
		if trim {
			frac = strings.TrimRight(frac, "0")
		}
		if frac != "" {
			s += "." + frac
		}
	}
	if neg {
		s = "-" + s
	}
	return s
}

// ParseRupees reads an amount like "1,23,456.78" or "₹ 500" into paise.
func ParseRupees(s string) (Paise, error) {
	v, err := parseFixed(s, 2)
	return Paise(v), err
}

// ParseRate reads a percentage like "4.3" or "0.15%".
func ParseRate(s string) (Rate, error) {
	v, err := parseFixed(s, ratePlaces)
	if err != nil {
		return 0, err
	}
	if Rate(v) > RateHundredPercent {
		return 0, fmt.Errorf("%q is more than 100%%", s)
	}
	return Rate(v), nil
}

// ParseQty reads a quantity like "1250.5".
func ParseQty(s string) (Qty, error) {
	v, err := parseFixed(s, qtyPlaces)
	return Qty(v), err
}

// Decimal is the plain rupee string, "1234.50".
func (p Paise) Decimal() string { return formatFixed(int64(p), 2, false) }

// String is the amount as an Indian reader writes it: ₹1,23,456.78.
func (p Paise) String() string {
	d := formatFixed(int64(p), 2, false)
	sign := ""
	if strings.HasPrefix(d, "-") {
		sign, d = "-", d[1:]
	}
	whole, frac, _ := strings.Cut(d, ".")
	return sign + "₹" + groupIndian(whole) + "." + frac
}

// groupIndian puts commas in the Indian place: thousands, then every two
// digits (lakhs, crores).
func groupIndian(whole string) string {
	if len(whole) <= 3 {
		return whole
	}
	head, tail := whole[:len(whole)-3], whole[len(whole)-3:]
	var parts []string
	for len(head) > 2 {
		parts = append([]string{head[len(head)-2:]}, parts...)
		head = head[:len(head)-2]
	}
	if head != "" {
		parts = append([]string{head}, parts...)
	}
	return strings.Join(parts, ",") + "," + tail
}

// String is the rate without trailing zeros, "4.3".
func (r Rate) String() string { return formatFixed(int64(r), ratePlaces, true) }

// String is the quantity without trailing zeros, "1250.5".
func (q Qty) String() string { return formatFixed(int64(q), qtyPlaces, true) }

func (p Paise) MarshalJSON() ([]byte, error) { return json.Marshal(p.Decimal()) }
func (r Rate) MarshalJSON() ([]byte, error)  { return json.Marshal(r.String()) }
func (q Qty) MarshalJSON() ([]byte, error)   { return json.Marshal(q.String()) }

// unmarshalFixed accepts a JSON string ("12.5") or a bare JSON number (12.5),
// reading the number's literal text rather than a float64.
func unmarshalFixed(b []byte, places int) (int64, error) {
	var s string
	if len(b) > 0 && b[0] == '"' {
		if err := json.Unmarshal(b, &s); err != nil {
			return 0, err
		}
	} else if string(b) == "null" {
		return 0, nil
	} else {
		s = string(b)
	}
	return parseFixed(s, places)
}

func (p *Paise) UnmarshalJSON(b []byte) error {
	v, err := unmarshalFixed(b, 2)
	if err != nil {
		return fmt.Errorf("amount: %w", err)
	}
	*p = Paise(v)
	return nil
}

func (r *Rate) UnmarshalJSON(b []byte) error {
	v, err := unmarshalFixed(b, ratePlaces)
	if err != nil {
		return fmt.Errorf("rate: %w", err)
	}
	if Rate(v) > RateHundredPercent {
		return errors.New("rate: more than 100%")
	}
	*r = Rate(v)
	return nil
}

func (q *Qty) UnmarshalJSON(b []byte) error {
	v, err := unmarshalFixed(b, qtyPlaces)
	if err != nil {
		return fmt.Errorf("quantity: %w", err)
	}
	*q = Qty(v)
	return nil
}

// mulDiv returns a*b/d rounded half up, computed exactly so that a large FOB
// value times a cap times a quantity cannot overflow.
func mulDiv(a, b, d int64) int64 {
	n := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	n.Add(n, big.NewInt(d/2))
	n.Quo(n, big.NewInt(d))
	if !n.IsInt64() {
		return 1<<63 - 1
	}
	return n.Int64()
}

// ApplyRate is amount × rate, rounded half up to the paisa.
func ApplyRate(amount Paise, rate Rate) Paise {
	return Paise(mulDiv(int64(amount), int64(rate), int64(RateHundredPercent)))
}

// PerUnit is a per-unit amount × a quantity, rounded half up to the paisa.
func PerUnit(perUnit Paise, q Qty) Paise {
	return Paise(mulDiv(int64(perUnit), int64(q), 1000))
}

// RatioOf is part/whole as a Rate (thousandths of a percent), rounded half up.
// It is used to report what share of a scrip's face value a sale realised.
func RatioOf(part, whole Paise) Rate {
	if whole <= 0 {
		return 0
	}
	return Rate(mulDiv(int64(part), int64(RateHundredPercent), int64(whole)))
}
