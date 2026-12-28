//declscope:core

package shellenv

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestParseReadsOnlyTerminatedEntriesAfterTheMarker(t *testing.T) {
	out := "rc のあいさつ\nX=before\x00" + marker + "PATH=/a:/b\x00MULTI=1\n2=3\x00EMPTY=\x00PWD=/p\x00OLDPWD=/o\x00SHLVL=2\x00_=/usr/bin/env\x00=odd\x00noequals\x00ログアウトの出力=x"
	want := map[string]string{"PATH": "/a:/b", "MULTI": "1\n2=3", "EMPTY": ""}
	if got := parse(out); !maps.Equal(got, want) {
		t.Fatalf("%q", got)
	}
}

func TestParseWithoutTheMarkerOrAnyEntry(t *testing.T) {
	for _, out := range []string{"", "PATH=/a\x00", marker, marker + "PATH=/a"} {
		if got := parse(out); len(got) != 0 {
			t.Fatalf("%q: %q", out, got)
		}
	}
}

func fake(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sh のスクリプトをシェルに見立てる")
	}
	path := filepath.Join(t.TempDir(), "shell")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestApplyLaysTheShellEnvironmentOverTheCurrentOne(t *testing.T) {
	t.Setenv("LOOP_KEPT", "kept")
	t.Setenv("LOOP_NEW", "old")
	t.Setenv("PWD", "/here")
	shell := fake(t, `[ "$1" = -lic ] || exit 9; export LOOP_NEW=new PWD=/elsewhere; exec /bin/sh -c "$2"`)
	if err := Apply(context.Background(), shell); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("LOOP_KEPT") != "kept" || os.Getenv("LOOP_NEW") != "new" || os.Getenv("PWD") != "/here" {
		t.Fatalf("%q %q %q", os.Getenv("LOOP_KEPT"), os.Getenv("LOOP_NEW"), os.Getenv("PWD"))
	}
}

func TestApplyKeepsTheEnvironmentWhenTheShellFailsOrHangs(t *testing.T) {
	t.Setenv("LOOP_NEW", "old")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, c := range []struct{ name, body string }{
		{"失敗", `export LOOP_NEW=new; /bin/sh -c "$2"; exit 1`},
		{"出力なし", "exit 0"},
		{"返らない", "exec sleep 20"},
	} {
		if err := Apply(ctx, fake(t, c.body)); err == nil || os.Getenv("LOOP_NEW") != "old" {
			t.Fatalf("%s: %v %q", c.name, err, os.Getenv("LOOP_NEW"))
		}
	}
}
