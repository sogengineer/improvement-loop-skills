//go:build unix

//declscope:core

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

const (
	exitCrash   = 3
	exitRefused = 1
)

func main() {
	os.Exit(run())
}

func run() int {
	s, err := script.Load(os.Getenv(script.Env))
	if err != nil {
		warn(err)
		return exitRefused
	}
	if filepath.Base(os.Args[0]) == "check" {
		return projectCheck(s)
	}
	if len(os.Args) > 2 && os.Args[1] == "plugin" {
		return plugin(s, os.Args[2])
	}
	raw, err := io.ReadAll(bufio.NewReader(os.Stdin))
	if err != nil {
		warn("依頼文を読めない:", err)
		return exitRefused
	}
	brief := string(raw)
	head := script.ParseHeader(brief)
	cwd, err := os.Getwd()
	if err != nil {
		warn("作業の場所が分からない:", err)
		return exitRefused
	}
	release, err := markActive(s.Scratch, cwd)
	if err != nil {
		warn(err)
		return exitRefused
	}
	defer release()
	count, err := countStart(s.Scratch, head.Step+"|"+head.Lane())
	if err != nil {
		warn(err)
		return exitRefused
	}
	name := filepath.Base(os.Args[0])
	start := script.Start{Name: name, Argv: os.Args[1:], Brief: brief, Cwd: cwd, Pid: os.Getpid(), Step: head.Step, Lane: head.Lane()}
	if err := script.AppendLine(s.Scratch, script.StartsFile, start); err != nil {
		warn(err)
		return exitRefused
	}
	stream := flagValue(os.Args[1:], "--output-format") == "stream-json"
	if stream {
		emit(map[string]any{"type": "system", "subtype": "init", "model": modelOf(os.Args[1:])})
	}
	return act(s, head, cwd, s.Behavior(name, head.Step, head.Lane(), count), stream)
}

func projectCheck(s script.Script) int {
	count, err := countStart(s.Scratch, "check|project")
	if err != nil {
		warn(err)
		return exitRefused
	}
	if s.Behavior("check", "check", "", count) == script.DoFlaky {
		say("--- FAIL: TestFlaky")
		return exitRefused
	}
	say("ok")
	return 0
}

// WHY: 本物の claude を呼ぶと、実行者の本物のプラグインの導入の記録が増える
func plugin(s script.Script, sub string) int {
	mark := filepath.Join(s.Scratch, pluginMark)
	switch sub {
	case "install":
		if err := os.WriteFile(mark, nil, 0o600); err != nil {
			warn("入れたしるしを書けない:", err)
			return exitRefused
		}
		say("installed")
		return 0
	case "list":
		_, err := os.Stat(mark)
		emit([]map[string]any{{"id": guardPlugin, "enabled": err == nil}})
		return 0
	}
	warn("偽の claude が知らない plugin の呼び方:", sub)
	return exitRefused
}

const (
	pluginMark  = "plugin-installed"
	guardPlugin = "improvement-loop-guards@improvement-loop-skills"
)

// WHY: 包みは出力の文言で終了理由を見分けるので、本物の CLI と違う文言にすると見分けられない
func act(s script.Script, head script.Header, cwd, do string, stream bool) int {
	switch do {
	case script.DoCrash:
		say("boom")
		return exitCrash
	case script.DoHang:
		say("working")
		hang := make(chan os.Signal, 1)
		signal.Notify(hang, syscall.SIGTERM)
		<-hang
		return exitCrash
	case script.DoDenied:
		say("permission denied: " + s.Denied)
		if stream {
			emit(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": "",
				"permission_denials": []map[string]string{{"tool_name": s.Denied}}})
		}
		return exitRefused
	case script.DoUsageLimit:
		say("Claude AI usage limit reached|" + strconv.FormatInt(s.ResetAt, 10))
		return exitRefused
	case script.DoProvider:
		say("API Error: ECONNREFUSED connection error")
		return exitRefused
	case script.DoDeniedOK:
		say("permission denied: " + s.Denied)
	}
	text, err := replyText(s, head, cwd, do)
	if err != nil {
		warn(err)
		return exitRefused
	}
	if head.ReplyPath != "" {
		if err := os.MkdirAll(filepath.Dir(head.ReplyPath), 0o700); err != nil {
			warn("返答の場所を作れない:", err)
			return exitRefused
		}
		if err := script.Replace(head.ReplyPath, []byte(text)); err != nil {
			warn(err)
			return exitRefused
		}
	}
	if !stream {
		sayRaw(text)
		return 0
	}
	emit(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": text,
		"usage": map[string]int64{"input_tokens": usageInput, "output_tokens": usageOutput, "cache_read_input_tokens": usageCache}})
	return 0
}

const (
	usageInput  = 1000
	usageOutput = 200
	usageCache  = 300
)

func emit(v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		warn("出力を作れない:", err)
		return
	}
	say(string(raw))
}

func flagValue(argv []string, key string) string {
	for i, a := range argv {
		if a == key && i+1 < len(argv) {
			return argv[i+1]
		}
	}
	return ""
}

func modelOf(argv []string) string {
	if m := flagValue(argv, "--model"); m != "" {
		return m
	}
	return "fake-default"
}

func markActive(scratch, cwd string) (func(), error) {
	dir := filepath.Join(scratch, script.ActiveDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("しるしのフォルダを作れない: %w", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("しるしを読めない: %w", err)
	}
	real := resolved(cwd)
	var alive []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == os.Getpid() || syscall.Kill(pid, 0) != nil {
			continue
		}
		other, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err == nil && resolved(string(other)) == real {
			alive = append(alive, pid)
		}
	}
	mark := filepath.Join(dir, strconv.Itoa(os.Getpid()))
	if err := os.WriteFile(mark, []byte(cwd), 0o600); err != nil {
		return nil, fmt.Errorf("しるしを書けない: %w", err)
	}
	if len(alive) > 0 {
		overlap := map[string]any{"pid": os.Getpid(), "cwd": cwd, "alive": alive}
		if err := script.AppendLine(scratch, script.OverlapsFile, overlap); err != nil {
			return nil, err
		}
	}
	return func() {
		_ = os.Remove(mark) // WHY: 消せなくても、生きていない pid のしるしは数えない
	}, nil
}

func resolved(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}

// WHY: 偽のエージェントは並んで起きるので、ロックの下で読み直さないと回数を数え落とす
func countStart(scratch, key string) (int, error) {
	lock, err := os.OpenFile(filepath.Join(scratch, script.CountsFile+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return 0, fmt.Errorf("数えのロックを開けない: %w", err)
	}
	defer func() {
		_ = lock.Close() // WHY: 閉じればロックも外れる
	}()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return 0, fmt.Errorf("数えのロックを取れない: %w", err)
	}
	path := filepath.Join(scratch, script.CountsFile)
	counts := map[string]int{}
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &counts); err != nil {
			return 0, fmt.Errorf("数えの形が違う: %w", err)
		}
	}
	counts[key]++
	raw, err := json.Marshal(counts)
	if err != nil {
		return 0, fmt.Errorf("数えを作れない: %w", err)
	}
	if err := script.Replace(path, raw); err != nil {
		return 0, err
	}
	return counts[key], nil
}

func warn(a ...any) {
	_, _ = fmt.Fprintln(os.Stderr, a...) // WHY: 標準エラーに書けなければ伝える先が無い
}

func say(a ...any) {
	_, _ = fmt.Fprintln(os.Stdout, a...) // WHY: 標準出力に書けなければ伝える先が無い
}

func sayRaw(text string) {
	_, _ = fmt.Fprint(os.Stdout, text) // WHY: 標準出力に書けなければ伝える先が無い
}
