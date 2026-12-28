//declscope:core

package dockertarget

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

const (
	commandTimeout = 120 * time.Second
	shownTail      = 300
)

type Target struct {
	Context string
	Builder string
}

type Run func(args []string) (code int, output string)

func Environment() []string {
	var out []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "BUILDX_BUILDER=") {
			out = append(out, kv)
		}
	}
	return out
}

func Exec(args []string) (code int, output string) {
	return Within(commandTimeout, args)
}

func Within(timeout time.Duration, args []string) (code int, output string) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := bounded.Command(ctx, args[0], args[1:]...)
	cmd.Env = Environment()
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode(), buf.String()
		}
		return -1, err.Error()
	}
	return 0, buf.String()
}

func tail(text string) string {
	text = strings.TrimSpace(text)
	runes := []rune(text)
	if len(runes) > shownTail {
		return string(runes[len(runes)-shownTail:])
	}
	return text
}

type builderRow struct {
	Name    string `json:"Name"`
	Driver  string `json:"Driver"`
	Current bool   `json:"Current"`
	Nodes   []struct {
		Name     string `json:"Name"`
		Endpoint string `json:"Endpoint"`
	} `json:"Nodes"`
}

func Resolve(run Run) (target Target, problem string) {
	code, text := run([]string{"docker", "context", "show"})
	name := strings.TrimSpace(text)
	if code != 0 || name == "" || strings.Contains(name, "\n") {
		return Target{}, fmt.Sprintf("今の Docker の context を確かめられない（docker context show）: %s", tail(text))
	}
	code, text = run([]string{"docker", "--context", name, "buildx", "ls", "--format", "json"})
	if code != 0 {
		return Target{}, fmt.Sprintf("builder の一覧を取れない（docker buildx ls）: %s", tail(text))
	}
	var current, named, first string
	for _, line := range strings.Split(text, "\n") {
		var row builderRow
		if !strings.HasPrefix(line, "{") || json.Unmarshal([]byte(line), &row) != nil || row.Driver != "docker" || row.Name == "" {
			continue
		}
		belongs := row.Name == name
		for _, n := range row.Nodes {
			belongs = belongs || n.Name == name || n.Endpoint == name
		}
		switch {
		case !belongs:
		case row.Current && current == "":
			current = row.Name
		case row.Name == name && named == "":
			named = row.Name
		}
		if belongs && first == "" {
			first = row.Name
		}
	}
	for _, builder := range []string{current, named, first} {
		if builder != "" {
			return Target{Context: name, Builder: builder}, ""
		}
	}
	return Target{}, fmt.Sprintf("context「%s」に属する組み込みの docker ドライバーの builder が無い（BuildKit のコンテナを作る builder は使わない）", name)
}
