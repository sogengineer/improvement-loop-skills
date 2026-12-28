//declscope:core

package lintrun

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestParsePinnedReadsBothVersionFileShapes(t *testing.T) {
	pinnedGo, err := parsePinned(golangci, "v2.8.0\ngo1.24\n")
	if err != nil || pinnedGo.version != "v2.8.0" || pinnedGo.bare() != "2.8.0" || pinnedGo.requirement != "1.24" {
		t.Fatalf("%v %+v", err, pinnedGo)
	}
	pinnedArchive, err := parsePinned(declscope, "v0.28.0\nabc  declscope_0.28.0_darwin_arm64.tar.gz\n\ndef declscope_0.28.0_linux_amd64.tar.gz\n")
	if err != nil {
		t.Fatal(err)
	}
	if sum, ok := pinnedArchive.checksums["declscope_0.28.0_linux_amd64.tar.gz"]; !ok || sum != "def" {
		t.Fatalf("検査値の表を引けない")
	}
	if _, ok := pinnedArchive.checksums["none"]; ok {
		t.Fatal("無い物に検査値は無い")
	}
	for _, bad := range []string{"", "  \n"} {
		if _, err := parsePinned(golangci, bad); err == nil {
			t.Fatalf("空の版のファイルは誤り: %q", bad)
		}
	}
	if _, err := parsePinned(declscope, "v1\nonlyonecolumn\n"); err == nil {
		t.Fatal("検査値の行は2列")
	}
}

func TestAssetNameFollowsTheReleaseNaming(t *testing.T) {
	pinned, err := parsePinned(declscope, "v0.28.0\n")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		goos, goarch, want string
	}{
		{"darwin", "arm64", "declscope_0.28.0_darwin_arm64.tar.gz"}, {"linux", "amd64", "declscope_0.28.0_linux_amd64.tar.gz"},
		{"windows", "amd64", "declscope_0.28.0_windows_amd64.zip"},
	}
	for _, c := range cases {
		if got, ok := assetName(pinned, c.goos, c.goarch); !ok || got != c.want {
			t.Fatalf("%s %s: %s", c.goos, c.goarch, got)
		}
	}
	if _, ok := assetName(pinned, "linux", "riscv64"); ok {
		t.Fatal("組み済みの archive が無い CPU は断る")
	}
	if binaryName("x.zip") != "declscope.exe" || binaryName("x.tar.gz") != "declscope" {
		t.Fatal("実行ファイルの名")
	}
}

func TestVersionInReadsTheVersionNumber(t *testing.T) {
	for text, want := range map[string]string{
		"golangci-lint has version v2.8.0 built with go1.24": "2.8.0", "declscope version 0.28.0": "0.28.0", "no number": "", "version vX": "",
	} {
		if got := versionIn(text); got != want {
			t.Fatalf("%q: %q", text, got)
		}
	}
}

func TestSampleConfigLowersTheThresholdsOnlyForTheSamples(t *testing.T) {
	text := "gocyclo:\n      min-complexity: 18\nfunlen:\n      lines: 90\n      statements: 66\n- name: argument-limit\n  arguments: [10]\n"
	got := sampleConfig(text, false)
	for _, part := range []string{"min-complexity: 4", "lines: 8\n      statements: 6", "arguments: [3]"} {
		if !strings.Contains(got, part) {
			t.Fatalf("%q が無い: %s", part, got)
		}
	}
	if sampleConfig(text, true) != text {
		t.Fatal("real の見本は本物の設定のまま")
	}
}

func TestHitFilesAreTheFilesOfTheLinterLines(t *testing.T) {
	out := "m/a.go:1:2: bad (gocyclo)\nb.go:3:4: bad (gocyclo)\nc.go:5:6: other (nestif)\nplain text\n"
	got := hitFiles(out, "gocyclo")
	if len(got) != 2 || !got["a.go"] || !got["b.go"] {
		t.Fatalf("%v", got)
	}
}

func TestEveryTargetSystemIsCheckedByTheRunSteps(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		sp := rapid.SampledFrom([]spec{golangci, declscope}).Draw(r, "spec")
		args := sp.runArgs("CFG")
		if args[len(args)-1] != "./..." || !strings.Contains(strings.Join(args, " "), "CFG") {
			r.Fatalf("全パッケージを設定つきで回す: %v", args)
		}
	})
}
