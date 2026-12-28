//declscope:core

package lintrun

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newHost(root string) host {
	return host{root: root, binDir: filepath.Join(root, "tools", ".bin"), out: &bytes.Buffer{}, errs: &bytes.Buffer{}}
}

func tarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPlaceArchiveTakesOnlyTheNamedBinaryAndIgnoresTheArchivePaths(t *testing.T) {
	root := t.TempDir()
	bins := newHost(root)
	archive := tarGz(t, map[string]string{"../../evil": "x", "dist/README": "doc", "dist/declscope": "BINARY"})
	path, err := bins.placeArchive("declscope_0.28.0_linux_amd64.tar.gz", archive)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil || string(body) != "BINARY" || path != filepath.Join(root, "tools", ".bin", "declscope") {
		t.Fatalf("%s %q %v", path, body, err)
	}
	if info, statErr := os.Stat(path); statErr != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("実行できる形で置く: %v", statErr)
	}
	if _, err := os.Stat(filepath.Join(root, "evil")); err == nil {
		t.Fatal("archive の中のパスを展開先に使った")
	}
	if _, err := bins.placeArchive("declscope_0.28.0_linux_amd64.tar.gz", tarGz(t, map[string]string{"dist/other": "x"})); err == nil {
		t.Fatal("実行ファイルが無い archive は誤り")
	}
}

func TestPlaceArchiveReadsAZip(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("dist/declscope.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("EXE")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	path, err := newHost(t.TempDir()).placeArchive("declscope_0.28.0_windows_amd64.zip", buf.Bytes())
	if err != nil || filepath.Base(path) != "declscope.exe" {
		t.Fatalf("%s %v", path, err)
	}
}

func TestDownloadReturnsTheBodyAndRejectsAnErrorStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/missing") {
			http.NotFound(w, r)
			return
		}
		if _, err := w.Write([]byte("payload")); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	bins := newHost(t.TempDir())
	if body, err := bins.download(server.URL + "/ok"); err != nil || string(body) != "payload" {
		t.Fatalf("%q %v", body, err)
	}
	if _, err := bins.download(server.URL + "/missing"); err == nil {
		t.Fatal("404 は誤り")
	}
}

func TestCandidatesAndProbe(t *testing.T) {
	root := t.TempDir()
	script := filepath.Join(root, "fake")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho \"tool version 1.2.3 $1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	bins := newHost(root)
	t.Setenv("DECLSCOPE", script)
	candidates := bins.candidates(declscope)
	if len(candidates) < 2 || candidates[0] != script || candidates[1] != filepath.Join(root, "tools", ".bin", "declscope") {
		t.Fatalf("環境変数・置き場の順: %v", candidates)
	}
	if got := versionIn(bins.probe(script, "--version")); got != "1.2.3" {
		t.Fatalf("%q", got)
	}
	if bins.probe(filepath.Join(root, "none"), "--version") != "" {
		t.Fatal("起こせない物の版は空")
	}
}
