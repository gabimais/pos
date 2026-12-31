package app

import "testing"

func TestCurrency(t *testing.T) {
	if got := currency(125090); got != "R$ 1.250,90" {
		t.Fatalf("currency(125090) = %q", got)
	}
}

func TestParseCommaDecimal(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  int64
	}{
		{"1.250,90", 125090},
		{"12,50", 1250},
		{"12.50", 1250},
	} {
		got, err := parseCommaDecimal(tc.input)
		if err != nil || got != tc.want {
			t.Fatalf("parseCommaDecimal(%q) = %d, %v; esperado %d", tc.input, got, err, tc.want)
		}
	}
}
