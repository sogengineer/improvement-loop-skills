//declscope:core

package boardhttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

const (
	talkBody  = `{"lane":null,"talk":[{"from":"human","text":"足して"}],"draft":{"title":"","change":"","criteria":[]}}`
	talkReply = `{"say":"直しました","draft":{"title":"","change":"c","criteria":["x"]}}`
)

type talkAbout struct {
	Lane        string
	Talk, Draft any
	Loop        *boardview.View
	Request     *boardview.ThemeDetail
}

// WHY: 両方のループを会話できる形にする。片方だけだと、鍵がループごとかを確かめられない
func talkSite(t *testing.T, talk func(context.Context, []byte) ([]byte, error)) *site {
	s := steerSite(t, themeRecord(t))
	for i := range s.loops {
		s.loops[i].Loop.Talks, s.loops[i].Talk = true, talk
		s.loops[i].Read = s.loops[0].Read
	}
	return s
}

func TestTalkAnswersEveryCase(t *testing.T) {
	calls := 0
	var talkErr error
	s := talkSite(t, func(ctx context.Context, _ []byte) ([]byte, error) {
		calls++
		until, ok := ctx.Deadline()
		left := time.Duration(until.UnixMilli()-int64(clock.Now())) * time.Millisecond
		if !ok || left > talkLimit+time.Second || left < talkLimit-time.Minute || talkLimit != 3*time.Minute {
			t.Errorf("待つ長さ %v %v", left, ok)
		}
		return []byte(talkReply), talkErr
	})
	for _, body := range []string{``, `[]`, `{}`, `{"talk":[]}`, `{"draft":{}}`, `{"lane":null,"talk":null,"draft":{}}`, `{"talk":[],"draft":null}`,
		`{"talk":[],"draft":{},"loop":{}}`, `{"talk":[],"draft":{},"request":{}}`, `{"lane":1,"talk":[],"draft":{}}`, talkBody + `{}`} {
		s.expect(body, s.post(talkPath, body, nil), 400, refused)
	}
	s.expect("無いループ", s.post(talkPath+"?loop=9", talkBody, nil), 404, refused)
	s.expect("無い要求", s.post(talkPath, `{"lane":"r1/乙","talk":[],"draft":{}}`, nil), 404, refused)
	s.expect("合言葉が無い", s.post(talkPath, talkBody, func(r *http.Request) { r.Header.Del(tokenHeader) }), 403, refused)
	s.expect("大きすぎる申告", s.post(talkPath, talkBody, func(r *http.Request) { r.ContentLength = bodyLimit + 1 }), 413, refused)
	s.expect("長さの無い本文", s.post(talkPath, talkBody, func(r *http.Request) { r.ContentLength = -1 }), 400, refused)
	s.expect("大きすぎる中身", s.post(talkPath, `{"talk":"`+strings.Repeat("a", bodyLimit)+`","draft":{}}`, nil), 413, refused)
	if w := s.get(talkPath); w.Code != 405 || w.Header().Get("Allow") != "POST" {
		t.Errorf("GET: %d %v", w.Code, w.Header())
	}
	s.loops[0].Loop.Talks = false
	s.expect("会話できないループ", s.post(talkPath, talkBody, nil), 400, refused)
	s.loops[0].Loop.Talks, s.loops[0].Talk = true, nil
	s.expect("口の無いループ", s.post(talkPath, talkBody, nil), 400, refused)
	s.loops[0].Talk = s.loops[1].Talk
	if calls != 0 {
		t.Fatalf("断ったのに起こした %d", calls)
	}

	if w := s.post(talkPath, talkBody, nil); w.Code != 200 || w.Body.String() != talkReply {
		t.Fatalf("返事: %d %s", w.Code, w.Body)
	}
	talkErr = errors.New("上限です")
	w := s.post(talkPath, talkBody, nil)
	s.expect("誤り", w, 502, failed)
	if w.Body.String() != `{"result":"failed","why":"上限です"}` {
		t.Errorf("知らせ %s", w.Body)
	}
	s.expect("時間切れ", s.post(talkPath, talkBody, func(r *http.Request) {
		ctx, cancel := context.WithDeadline(r.Context(), time.Unix(1, 0).UTC())
		t.Cleanup(cancel)
		s.loops[0].Talk = func(ctx context.Context, _ []byte) ([]byte, error) { return nil, ctx.Err() }
		*r = *r.WithContext(ctx)
	}), 504, late)
	s.unread = errors.New("読めない")
	s.expect("読めない記録", s.post(talkPath, talkBody, nil), 503, failed)
}

func TestTalkSendsTheMaterialAsOneLine(t *testing.T) {
	var got []byte
	s := talkSite(t, func(_ context.Context, about []byte) ([]byte, error) {
		got = about
		return []byte(talkReply), nil
	})
	text := rapid.OneOf(rapid.String(), rapid.SampledFrom([]string{"a\nb\r\n", `"}\`, "😀", "\x00\x1b\u2028\u2029", "</script>", "材料:\n{}"}))
	rapid.Check(t, func(r *rapid.T) {
		lane := rapid.SampledFrom([]string{"", "r1/甲"}).Draw(r, "lane")
		talk := []any{map[string]any{"from": "human", "text": text.Draw(r, "text")}}
		draft := map[string]any{"title": text.Draw(r, "title"), "change": text.Draw(r, "change"), "criteria": []any{text.Draw(r, "criterion")}}
		body, err := json.MarshalIndent(map[string]any{"lane": lane, "talk": talk, "draft": draft}, "", "\t")
		if err != nil {
			r.Fatal(err)
		}
		if w := s.post(talkPath, string(body), nil); w.Code != 200 {
			r.Fatalf("%d %s", w.Code, w.Body)
		}
		var about talkAbout
		if err := json.Unmarshal(got, &about); err != nil || strings.ContainsAny(string(got), "\n\r\u2028\u2029") {
			r.Fatalf("1行の JSON でない %v %q", err, got)
		}
		if about.Lane != lane || !reflect.DeepEqual(about.Talk, any(talk)) || !reflect.DeepEqual(about.Draft, any(draft)) {
			r.Fatalf("届いた字が違う %q", got)
		}
		if about.Loop == nil || len(about.Loop.Themes) != 1 || (about.Request != nil) != (lane != "") {
			r.Fatalf("ループと要求 %q", got)
		}
		if about.Request != nil && len(about.Request.Path) == 0 {
			r.Fatalf("要求の中身が無い %q", got)
		}
	})
}

func TestTalkIsOneAtATimeForEachLoop(t *testing.T) {
	var s *site
	depth := 0
	var answer error
	s = talkSite(t, func(context.Context, []byte) ([]byte, error) {
		depth++
		if depth == 1 {
			s.expect("同じループの2つ目", s.post(talkPath, talkBody, nil), 409, busy)
			if w := s.post(talkPath+"?loop="+secondKey, talkBody, nil); w.Code != 200 {
				t.Errorf("別のループ: %d %s", w.Code, w.Body)
			}
		}
		return []byte(talkReply), answer
	})
	for _, what := range []string{"1つ目", "終わった後"} {
		depth = 0
		if w := s.post(talkPath, talkBody, nil); w.Code != 200 {
			t.Fatalf("%s: %d %s", what, w.Code, w.Body)
		}
	}
	answer = errors.New("落ちた")
	s.expect("失敗", s.post(talkPath, talkBody, nil), 502, failed)
	answer = nil
	if w := s.post(talkPath, talkBody, nil); w.Code != 200 {
		t.Fatalf("失敗の後: %d %s", w.Code, w.Body)
	}
	s.unread = errors.New("読めない")
	s.expect("読めない記録", s.post(talkPath, talkBody, nil), 503, failed)
	s.expect("読めなかった後も鍵が外れる", s.post(talkPath, talkBody, nil), 503, failed)
}

// WHY: 鍵・読み・起こし方をつないで確かめるには、偽の物を指す設定と本物の Finder が要る
func talkLoop(t *testing.T, reply string) (s *site, root, bin string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root, bin = t.TempDir(), t.TempDir()
	script := filepath.Join(bin, "claude-fake")
	writeFile(t, script, "#!/bin/sh\nd=\"$(dirname \"$0\")\"\ncat > /dev/null\n. \"$d/reply\"\n")
	if err := os.Chmod(script, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(bin, "reply"), reply)
	config := filepath.Join(root, "a", "config.yaml")
	body := "reports-dir: " + filepath.Join(root, "a") + "\nproject-dir: " + filepath.Join(root, "project") + "\nharness:\n  runner:\n    command: " + script + "\n"
	writeFile(t, config, body)
	writeFile(t, filepath.Join(root, "project", "main.go"), "package main\n")
	writeFile(t, filepath.Join(root, "a", "requests", "2026-01-02-board-1.md"), "# 前の要求\n")
	given, err := settings.Read(config)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, settings.Pinned(given.Loop), body)
	line, err := recordfile.EncodeLine(domain.NewLoopStartedEntry(1, "go-2", "digest", 1))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, settings.Record(given.Loop), string(line)+"\n")
	s = newSite(t)
	finder := &source.Finder{Configs: []string{config}, Log: io.Discard}
	s.server.Loops = finder.List
	return s, root, bin
}

func talkPrinting(lines ...string) string {
	return "cat <<'END'\n" + strings.Join(lines, "\n") + "\nEND\n"
}

func TestTalkReturnsOnlyTheLastResultOfClaude(t *testing.T) {
	s, _, bin := talkLoop(t, "")
	query := "?loop=" + s.server.Loops()[0].Loop.Key
	ok := `{"type":"result","structured_output":` + talkReply + `}`
	long := strings.Repeat("字", 305)
	for name, c := range map[string]struct {
		reply string
		code  int
		why   string
	}{
		"said":          {talkPrinting(ok), 200, ""},
		"later wins":    {talkPrinting(`{"type":"result","structured_output":{"say":"古い"}}`, ok), 200, ""},
		"noise":         {talkPrinting("warning: x", `{"type":"assistant"}`, ok, `{"broken`, `{"type":"system","structured_output":{}}`), 200, ""},
		"later error":   {talkPrinting(ok, `{"type":"result","is_error":true,"result":"上限です"}`), 502, "上限です"},
		"no structured": {talkPrinting(`{"type":"result","result":"文だけ"}`), 502, "文だけ"},
		"null":          {talkPrinting(`{"type":"result","result":"空","structured_output":null}`), 502, "空"},
		"is error":      {talkPrinting(`{"type":"result","is_error":true,"result":"usage limit","structured_output":{}}`), 502, "usage limit"},
		"exit":          {talkPrinting(ok) + "echo ' 落ちた ' >&2\nexit 3\n", 502, "落ちた \n\nexit status 3"},
		"order":         {talkPrinting(`{"type":"result","result":"知らせ"}`) + "echo 誤り >&2\nexit 1\n", 502, "知らせ\n誤り\n\nexit status 1"},
		"silent":        {":\n", 502, ""},
		"cut":           {talkPrinting(`{"type":"result","result":"` + long + `"}`), 502, strings.Repeat("字", 300)},
	} {
		writeFile(t, filepath.Join(bin, "reply"), c.reply)
		w := s.post(talkPath+query, talkBody, nil)
		if c.code == 200 {
			if w.Code != 200 || w.Body.String() != talkReply {
				t.Errorf("%s: %d %s", name, w.Code, w.Body)
			}
			continue
		}
		var got struct{ Result, Why string }
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != c.code || got.Result != failed || got.Why != c.why || !utf8.ValidString(got.Why) {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
}

func filesUnder(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			out[path] = "dir"
			return err
		}
		raw, err := os.ReadFile(path)
		out[path] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTalkWritesNothing(t *testing.T) {
	s, root, bin := talkLoop(t, talkPrinting(`{"type":"result","structured_output":`+talkReply+`}`))
	list := s.server.Loops
	s.server.Loops = func() []boardview.LoopSource {
		out := list()
		out[0].Place = func(string, string) error { t.Error("Place を呼んだ"); return nil }
		out[0].Cancel = func(string) error { t.Error("Cancel を呼んだ"); return nil }
		return out
	}
	query := "?loop=" + list()[0].Loop.Key
	s.server.Board() // WHY: 記録の読みはランナーのロックのファイルを作る。画面は会話の前に板を読んでいる
	before := filesUnder(t, root)
	if w := s.post(talkPath+query, talkBody, nil); w.Code != 200 || w.Body.String() != talkReply {
		t.Fatalf("返事: %d %s", w.Code, w.Body)
	}
	writeFile(t, filepath.Join(bin, "reply"), "exit 1\n")
	s.expect("失敗", s.post(talkPath+query, talkBody, nil), 502, failed)
	if after := filesUnder(t, root); !reflect.DeepEqual(before, after) {
		t.Fatalf("会話で変わった\n前 %v\n後 %v", before, after)
	}
	if len(s.calls) != 0 {
		t.Fatalf("子のコマンド %v", s.calls)
	}
}
