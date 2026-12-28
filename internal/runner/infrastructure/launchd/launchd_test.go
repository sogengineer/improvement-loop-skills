//declscope:namespace launchd

package launchd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlistRestartsOnlyAfterAFailedExit(t *testing.T) {
	got := string(Plist(Spec{Label: Label("/l/config.yaml"), Program: "/usr/local/bin/loopctl", Args: []string{"runner", "--config", "/l/a&b.yaml"},
		LogPath: "/l/runner.out", Env: map[string]string{"PATH": "/usr/bin:/bin", "LOOP_ENGINE_CTL": "/e/loopctl.py"}}))
	for _, want := range []string{
		"<string>improvement-loop.runner.", "<string>/usr/local/bin/loopctl</string>\n\t\t<string>runner</string>", "<string>/l/a&amp;b.yaml</string>",
		"<key>RunAtLoad</key>\n\t<true/>", "<key>SuccessfulExit</key>\n\t\t<false/>", "<key>LOOP_ENGINE_CTL</key>", "<key>StandardErrorPath</key>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("plist に %q が無い:\n%s", want, got)
		}
	}
	if a, b := Label("/l/config.yaml"), Label("/l/config.yaml"); a != b || a == Label("/m/config.yaml") {
		t.Fatal("名がループごとに1つに決まらない")
	}
}

// WHY: 本物のフォルダと launchctl を使うと、この Mac にジョブが登録される
func TestInstallAndUninstallCallLaunchctl(t *testing.T) {
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	fake := filepath.Join(dir, "launchctl")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\necho \"$@\" >> "+calls+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	agents := filepath.Join(dir, "LaunchAgents")
	s := NewService(agents, fake, 501)
	path, err := s.Install(Spec{Label: "x.runner", Program: "/bin/loopctl", LogPath: "/l/out"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil || path != filepath.Join(agents, "x.runner.plist") {
		t.Fatalf("plist が無い: %s %v", path, err)
	}
	if err := s.Uninstall("x.runner"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("外した後も plist が残った")
	}
	if !s.Registered("x.runner") {
		t.Fatal("launchctl が通したのに、登録が無いと読んだ")
	}
	if err := s.Kick("x.runner"); err != nil {
		t.Fatal(err)
	}
	if NewService(agents, filepath.Join(dir, "none"), 501).Registered("x.runner") {
		t.Fatal("launchctl の無い機械で、登録があると読んだ")
	}
	got, err := os.ReadFile(calls)
	want := "bootout gui/501/x.runner\nbootstrap gui/501 " + path + "\nbootout gui/501/x.runner\nprint gui/501/x.runner\nkickstart gui/501/x.runner\n"
	if err != nil || string(got) != want {
		t.Fatalf("launchctl の呼び方が %q（期待 %q）", got, want)
	}
}
