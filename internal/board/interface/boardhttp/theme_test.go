//declscope:core

package boardhttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestThemeIsServedOnlyForAKnownLoopAndLane(t *testing.T) {
	s := newSite(t)
	intake := `{"intake":{"requests":[{"id":"a","title":"甲","source":"ai","verdict":"adopt","theme":"甲"}]}}`
	run := domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1)
	ended, err := domain.NewJudgedEntry(domain.NewStamp(3, 1, "r1", 1), run, domain.GatePass, false, intake)
	if err != nil {
		t.Fatal(err)
	}
	s.snap.Entries = []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "digest", 1), domain.NewIssuedEntry(domain.NewStamp(2, 1, "r1", 1), run, 100), ended}

	theme := "/theme.json?loop=" + firstKey + "&lane=r1%2F%E7%94%B2"
	ok := s.get(theme)
	var got boardview.ThemeDetail
	if err := json.Unmarshal(ok.Body.Bytes(), &got); err != nil || ok.Code != http.StatusOK || got.Schema != boardview.Schema || len(got.Handoffs) != 1 {
		t.Fatalf("テーマの中身: %d %s", ok.Code, ok.Body)
	}
	if ok.Header().Get("Cache-Control") != "no-store" || ok.Header().Get("Content-Security-Policy") == "" {
		t.Errorf("頭: %v", ok.Header())
	}
	for path, want := range map[string]int{
		"/theme.json?loop=none&lane=r1%2F%E7%94%B2":         http.StatusNotFound,
		"/theme.json?loop=" + firstKey + "&lane=r1%2Fnone":  http.StatusNotFound,
		"/theme.json?loop=" + firstKey:                      http.StatusNotFound,
		"/theme.json?loop=" + secondKey + "&lane=r1%2Fnone": http.StatusServiceUnavailable,
	} {
		if code := s.get(path).Code; code != want {
			t.Errorf("%s: %d（%d のはず）", path, code, want)
		}
	}
	foreign := httptest.NewRequest(http.MethodGet, theme, nil)
	foreign.Host = "evil.example"
	if code := s.serve(foreign).Code; code != http.StatusForbidden {
		t.Errorf("別の Host: %d", code)
	}
}
