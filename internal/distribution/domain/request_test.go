//declscope:core

package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestTheFirstLineBecomesTheTitle(t *testing.T) {
	got, err := NewRequest("  読めない\n\n理由が分からない\n  ")
	if err != nil || got.Title() != "読めない" || got.Body() != "理由が分からない" {
		t.Fatalf("%q %q %v", got.Title(), got.Body(), err)
	}
}

func TestATitleOver120RunesIsCutAndTheWholeTextBecomesTheBody(t *testing.T) {
	for _, n := range []int{119, 120, 121} {
		text := strings.Repeat("あ", n)
		got, err := NewRequest(text)
		if err != nil {
			t.Fatal(err)
		}
		title, body := text, ""
		if n > 120 {
			title, body = strings.Repeat("あ", 119)+"…", text
		}
		if got.Title() != title || got.Body() != body {
			t.Errorf("%d字: 題 %d字 本文 %d字", n, len([]rune(got.Title())), len([]rune(got.Body())))
		}
	}
}

func TestAnEmptyOrTooLongRequestIsRefused(t *testing.T) {
	if _, err := NewRequest(" \n "); !errors.Is(err, ErrEmptyRequest) {
		t.Fatalf("空を通した %v", err)
	}
	if _, err := NewRequest("題\n" + strings.Repeat("あ", 2000)); err != nil {
		t.Fatalf("2000字を断った %v", err)
	}
	if _, err := NewRequest("題\n" + strings.Repeat("あ", 2001)); !errors.Is(err, ErrLongRequest) {
		t.Fatalf("2001字を通した %v", err)
	}
}
