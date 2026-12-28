package main

import (
	"strings"
	"testing"
)

func TestGlossaryWordsSplitOnPunctuationAndDigits(t *testing.T) {
	cases := map[string][]string{
		"stage-card": {"stage", "card"},
		"stage.id":   {"stage", "id"},
		"Stage2":     {"stage", "2"},
		"card_id":    {"card", "id"},
		"Cores":      {"cores"},
	}
	for in, want := range cases {
		if got := glossaryWords(in); strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("glossaryWords(%q) = %v（期待 %v）", in, got, want)
		}
	}
}
