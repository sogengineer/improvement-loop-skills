//declscope:core

package boardhttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

// WHY: 値を落とし、キーと型だけを残す。空でない並びは要素の形をまとめる
func shapeOf(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, one := range x {
			out[k] = shapeOf(one)
		}
		return out
	case []any:
		out := []any{}
		for _, one := range x {
			out = append(out, shapeOf(one))
		}
		return out
	}
	return fmt.Sprintf("%T", v)
}

func TestTheDataKeepsItsShapeAndStaysJapaneseUnlessEnglishIsAsked(t *testing.T) {
	s := steerSite(t, themeRecord(t))
	theme := "/theme.json?loop=" + firstKey + "&lane=r1%2F%E7%94%B2"
	for _, path := range []string{"/board.json?", theme + "&"} {
		read := func(query string) (string, any) {
			w := s.get(path + query)
			var value any
			if err := json.Unmarshal(w.Body.Bytes(), &value); err != nil || w.Code != http.StatusOK {
				t.Fatal(path, query, w.Code, err)
			}
			return w.Body.String(), shapeOf(value)
		}
		plain, shape := read("")
		for _, query := range []string{"lang=ja", "lang=fr", "lang="} {
			if got, _ := read(query); got != plain {
				t.Errorf("%s%s: 言語を渡さない字と違う\n%s\n%s", path, query, got, plain)
			}
		}
		english, spoken := read("lang=en")
		if !reflect.DeepEqual(spoken, shape) {
			t.Errorf("%s: 英語でキーか型が違う\n%v\n%v", path, spoken, shape)
		}
		if path == "/board.json?" && english == plain {
			t.Errorf("%s: 英語でも字が変わらない %s", path, plain)
		}
	}
}

func TestTalkAsksTheAgentToAnswerInTheLanguageOfTheScreen(t *testing.T) {
	var got []byte
	s := talkSite(t, func(_ context.Context, about []byte) ([]byte, error) {
		got = about
		return []byte(talkReply), nil
	})
	for query, want := range map[string]string{"&lang=en": "en", "&lang=ja": "ja", "": "ja"} {
		w := s.post(talkPath+"?loop="+firstKey+query, talkBody, nil)
		var about struct{ Language string }
		if err := json.Unmarshal(got, &about); err != nil || w.Code != http.StatusOK || about.Language != want {
			t.Errorf("%q: %d %v %q（%q のはず）", query, w.Code, err, about.Language, want)
		}
	}
}

func TestOnlyTheAppPageCarriesTheFirstLanguage(t *testing.T) {
	s := newSite(t)
	for _, c := range []struct {
		embedded bool
		given    message.Language
		want     []string
	}{
		{true, message.English, []string{`<meta name="loop-board-language" content="en">`}},
		{true, `"><script>`, []string{`<meta name="loop-board-language" content="ja">`}},
		{false, message.English, nil},
	} {
		h, err := s.server.Handler(Access{Scheme: "http", Hosts: []string{testHost}, Embedded: c.embedded, Language: c.given})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Host = testHost
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var found []string
		for _, tag := range strings.SplitAfter(w.Body.String(), ">") {
			if strings.Contains(tag, "loop-board-language") {
				found = append(found, tag)
			}
		}
		if !slices.Equal(found, c.want) {
			t.Errorf("%+v: %q", c, found)
		}
	}
}
