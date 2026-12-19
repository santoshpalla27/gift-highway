package services

import "testing"

func TestNormalizeOrderSource(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{name: "Meta", source: "meta", want: "meta"},
		{name: "Meta with mixed case and spaces", source: " MeTa ", want: "meta"},
		{name: "existing source", source: "insta_ads", want: "insta_ads"},
		{name: "custom source", source: "Trade Show", want: "Trade Show"},
		{name: "no source", source: "", want: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := normalizeOrderSource(test.source); got != test.want {
				t.Errorf("normalizeOrderSource(%q) = %q, want %q", test.source, got, test.want)
			}
		})
	}
}
