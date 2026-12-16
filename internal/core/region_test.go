package core

import (
	"slices"
	"testing"
)

func TestRegion(t *testing.T) {
	for name, want := range map[string]string{
		"🇯🇵 Tokyo 1": "JP", "🇨🇭 01": "CH", "美国凤凰城1号-0.1倍率": "US",
		"美國2": "US", "Los Angeles": "US", "USA_02": "US", "us03": "US",
		"SG-1": "SG", "香港": "HK", "臺灣": "TW", "狮城": "SG",
		"Russia": "RU", "印度尼西亚": "ID", "business": "", "特殊线路": "", "USSR": "",
	} {
		if got := Region(name); got != want {
			t.Errorf("Region(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestCandidates(t *testing.T) {
	all := []string{"US02", "DIRECT", "REJECT", "JP01", "US01", "US02", "unknown"}
	for code, want := range map[string][]string{
		"":   {"JP01", "US01", "US02", "unknown"},
		"US": {"US01", "US02"},
		"SG": nil,
	} {
		if got := Candidates(all, code); !slices.Equal(got, want) {
			t.Errorf("Candidates(%q) = %v, want %v", code, got, want)
		}
	}
}
