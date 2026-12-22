package rates

import (
	"math"
	"testing"
)

func TestCost(t *testing.T) {
	million := Tokens{Input: 1e6, Output: 1e6, CacheRead: 1e6, Write5m: 1e6, Write1h: 1e6}
	own := map[string]Price{"gpt-9": {Input: 1, Output: 2, CacheRead: 0.5, CacheWrite: 3}, "claude-opus-5": {Output: 1}}
	for _, c := range []struct {
		of    Tariff
		usd   float64
		known bool
	}{
		{Tariff{Model: "claude-opus-5-6"}, 4 + 20 + 0.20 + 5 + 8, true},
		{Tariff{Model: "claude-opus-5-6[1m]"}, 4 + 20 + 0.20 + 5 + 8, true},
		{Tariff{Model: "claude-haiku-4-5-20251001"}, 1 + 5 + 0.10 + 1.25 + 2, true},
		{Tariff{Model: "claude-opus-5-5", Fast: true}, 2 * (4 + 20 + 0.20 + 5 + 8), true},
		{Tariff{Model: "claude-sonnet-5-6", Fast: true}, 0, false},
		{Tariff{Model: "claude-haiku-5-5"}, 0.10 + 0.50 + 0.01 + 0.125 + 0.20, true},
		{Tariff{Model: "claude-haiku-5-5", Long: true}, 0.50 + 2.50 + 0.05 + 0.625 + 1, true},
		{Tariff{Model: "claude-opus-5-5", Long: true}, 4 + 20 + 0.20 + 5 + 8, true},
		{Tariff{Model: "claude-nova-9"}, 0, false},
		{Tariff{Model: "claude-opus-5-60"}, 0, false},
		{Tariff{Model: "gpt-5-2025-08-07"}, 1.25 + 10 + 0.125, true},
		{Tariff{Model: "openai/gpt-5.1-codex-mini"}, 0.25 + 2 + 0.025, true},
		{Tariff{Model: "gpt-9-codex"}, 0, false},
		{Tariff{}, 0, false},
		{Tariff{Model: "gpt-9"}, 1 + 2 + 0.5 + 3 + 3, true},
		{Tariff{Model: "claude-opus-5"}, 1, true},
	} {
		usd, known := Cost(c.of, million, own)
		if known != c.known || math.Abs(usd-c.usd) > 1e-9 {
			t.Errorf("%+v: %v %v, want %v %v", c.of, usd, known, c.usd, c.known)
		}
	}
}

func TestTokens(t *testing.T) {
	a, b := Tokens{1, 2, 3, 4, 5}, Tokens{5, 4, 3, 2, 1}
	if a.Plus(b) != (Tokens{6, 6, 6, 6, 6}) || a.Plus(b).Minus(b) != a || a.Prompt() != 13 {
		t.Error("sums")
	}
}
