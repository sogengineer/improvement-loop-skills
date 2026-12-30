//go:build unix

//declscope:core

package boardcli

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/distbuild"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/usercache"
)

const tailHost = "mac.example.ts.net"

func TestAWrongTailnetNameIsRefusedBeforeStarting(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cases := map[string][]string{
		"2つ目": {"--tailscale-name", tailHost, "--tailscale-name", tailHost}, "--print": {"--tailscale-name", tailHost, "--print"},
		"--screen": {"--screen", "--tailscale-name", tailHost}, "空白で2つ": {"--tailscale-name", tailHost, "other.example.ts.net"},
	}
	for _, given := range []string{"https://" + tailHost, tailHost + "/a", "*", "100.64.0.1", "mac", "MAC.example.ts.net", tailHost + ".", tailHost + ":443", tailHost + ":65536", ""} {
		cases["名前 "+given] = []string{"--loops", t.TempDir(), "--tailscale-name=" + given}
	}
	for _, locale := range []string{"ja_JP.UTF-8", "en_US.UTF-8"} {
		t.Setenv("LC_ALL", locale)
		example := map[string]string{"ja_JP.UTF-8": "例: ", "en_US.UTF-8": "e.g. "}[locale]
		for name, args := range cases {
			var out, log bytes.Buffer
			code := Main(args, nil, &out, &log)
			said := log.String()
			if code != exitUsage || out.Len() != 0 || !strings.Contains(said, example) || !strings.Contains(said, tailHost) {
				t.Errorf("%s %s: %d %q %q", locale, name, code, out.String(), said)
			}
		}
	}
}

// WHY: 組み立て済みの画面を先に置かないと、起こす試験が Docker を要る
func builtScreen(t *testing.T) (root string) {
	t.Helper()
	home, root := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("LOOP_SKILLS_ROOT", root)
	source := filepath.Join(root, "skills", "improvement-loop", "board")
	for _, name := range []string{"Dockerfile", ".dockerignore", "index.html", "package.json", "pnpm-lock.yaml", "pnpm-workspace.yaml",
		"tsconfig.json", "vite.config.ts", "scripts/emit-licenses.ts", "src/a.ts"} {
		put(t, filepath.Join(source, name), name)
	}
	cache, err := usercache.Dir("board")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := distbuild.Screen(source, cache, func(_, to string) error {
		put(t, filepath.Join(to, "index.html"), "<head></head>")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return root
}

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// WHY: URL の行は合図を受ける用意の後に出るので、読めた後に止めれば時計を待たない
func started(t *testing.T, lines int, args ...string) []string {
	t.Helper()
	read, write := io.Pipe()
	var log bytes.Buffer
	var g errgroup.Group
	code := exitOK
	g.Go(func() error {
		code = Main(args, nil, write, &log)
		return write.Close()
	})
	in := bufio.NewScanner(read)
	var out []string
	for len(out) < lines && in.Scan() {
		out = append(out, in.Text())
	}
	if len(out) == lines {
		if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
			t.Fatal(err)
		}
	}
	for in.Scan() {
		out = append(out, in.Text())
	}
	if err := g.Wait(); err != nil || code != exitOK {
		t.Fatalf("%v: %d %v %s", args, code, err, log.String())
	}
	return out
}

// WHY: 空いている番号に任せると、出る URL の番号が正しいかを比べる相手が無い
func freePort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err := errors.Join(err, ln.Close()); err != nil {
		t.Fatal(err)
	}
	return port
}

func TestTheStartupLinesSayWhoCanSendOrders(t *testing.T) {
	root := builtScreen(t)
	// WHY: tailscale が入っていない機械でも起きることを、何も見つからない PATH で確かめる
	t.Setenv("PATH", t.TempDir())
	for locale, said := range map[string]string{
		"ja_JP.UTF-8": "この名前につながる端末からは、ループへの指示も書けます。",
		"en_US.UTF-8": "Devices that can reach this name can also send instructions to your loops.",
	} {
		t.Setenv("LC_ALL", locale)
		for _, name := range []string{tailHost, tailHost + ":8443"} {
			port := freePort(t)
			want := []string{"http://127.0.0.1:" + port + "/", "https://" + name + "/ " + said}
			if out := started(t, 2, "--loops", root, "--port", port, "--tailscale-name", name); !slices.Equal(out, want) {
				t.Errorf("%s: %q", locale, out)
			}
		}
		port := freePort(t)
		if out := started(t, 1, "--loops", root, "--port", port); !slices.Equal(out, []string{"http://127.0.0.1:" + port + "/"}) {
			t.Errorf("%s 名前なし: %q", locale, out)
		}
	}
}
