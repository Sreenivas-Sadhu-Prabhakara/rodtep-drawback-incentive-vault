package incentive

import (
	"encoding/json"
	"testing"
)

func TestParseRupees(t *testing.T) {
	cases := []struct {
		in   string
		want Paise
		bad  bool
	}{
		{"0", 0, false},
		{"", 0, false},
		{"500", 50000, false},
		{"₹ 1,23,456.78", 12345678, false},
		{"Rs. 10.5", 1050, false},
		{".5", 50, false},
		{"12.", 1200, false},
		{"1.234", 0, true},
		{"-5", 0, true},
		{"12a", 0, true},
		{".", 0, true},
		{"99999999999999999999", 0, true},
	}
	for _, c := range cases {
		got, err := ParseRupees(c.in)
		if c.bad {
			if err == nil {
				t.Errorf("ParseRupees(%q) = %d, want an error", c.in, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("ParseRupees(%q) = %d, %v; want %d", c.in, got, err, c.want)
		}
	}
}

func TestParseRate(t *testing.T) {
	if r, err := ParseRate("4.3%"); err != nil || r != 4300 {
		t.Fatalf("4.3%% = %d, %v", r, err)
	}
	if r, err := ParseRate("0.15"); err != nil || r != 150 {
		t.Fatalf("0.15 = %d, %v", r, err)
	}
	if _, err := ParseRate("100.001"); err == nil {
		t.Fatal("a rate over 100% must be refused")
	}
	if _, err := ParseRate("1.2345"); err == nil {
		t.Fatal("four decimal places must be refused")
	}
}

func TestPaiseString(t *testing.T) {
	cases := map[Paise]string{
		0:            "₹0.00",
		5:            "₹0.05",
		99999:        "₹999.99",
		100000:       "₹1,000.00",
		12345678:     "₹1,23,456.78",
		123456789012: "₹1,23,45,67,890.12",
		-150000:      "-₹1,500.00",
	}
	for in, want := range cases {
		if got := in.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", int64(in), got, want)
		}
	}
	if got := Rate(4300).String(); got != "4.3" {
		t.Errorf("Rate 4300 = %q", got)
	}
	if got := Qty(1250500).String(); got != "1250.5" {
		t.Errorf("Qty = %q", got)
	}
}

func TestJSONRoundTripIsExact(t *testing.T) {
	type row struct {
		P Paise `json:"p"`
		R Rate  `json:"r"`
		Q Qty   `json:"q"`
	}
	in := row{P: 12345678, R: 4300, Q: 1500}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"p":"123456.78","r":"4.3","q":"1.5"}` {
		t.Fatalf("marshalled %s", raw)
	}
	var out row
	if err := json.Unmarshal(raw, &out); err != nil || out != in {
		t.Fatalf("round trip %+v, %v", out, err)
	}
	// A bare JSON number is read from its literal text, never through float64.
	if err := json.Unmarshal([]byte(`{"p":0.29,"r":0.1,"q":3}`), &out); err != nil {
		t.Fatal(err)
	}
	if out.P != 29 || out.R != 100 || out.Q != 3000 {
		t.Fatalf("bare numbers %+v", out)
	}
	if err := json.Unmarshal([]byte(`{"p":"-1"}`), &out); err == nil {
		t.Fatal("negative amount accepted")
	}
}

func TestRounding(t *testing.T) {
	// 12,345.67 at 4.3% is 530.86381 → 530.86.
	if got := ApplyRate(1234567, 4300); got != 53086 {
		t.Errorf("ApplyRate = %d", got)
	}
	// exactly half a paisa rounds up
	if got := ApplyRate(1, 50000); got != 1 {
		t.Errorf("half paisa = %d", got)
	}
	// ₹30.00 a piece × 1,200.5 pieces = 36,015.00
	if got := PerUnit(3000, 1200500); got != 3601500 {
		t.Errorf("PerUnit = %d", got)
	}
	// very large values do not overflow
	if got := PerUnit(1_000_000_000, 1_000_000_000_000); got != 1_000_000_000_000_000_000 {
		t.Errorf("large PerUnit = %d", got)
	}
	if got := RatioOf(9650000, 10000000); got != 96500 {
		t.Errorf("RatioOf = %d", got)
	}
	if got := RatioOf(1, 0); got != 0 {
		t.Errorf("RatioOf by zero = %d", got)
	}
}
