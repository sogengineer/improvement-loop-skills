//declscope:core

// WHY: archive の中のパスを展開先に使うと置き場の外へ書けるので、実行ファイル1つを名前で取り出す
package lintrun

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	exitUsage    = 2
	usageText    = "使い方: loopctl dev lintrun <golangci|declscope> <run|samples> [--root DIR]"
	fetchTimeout = 120 * time.Second
)

func Main(args []string, stdout, stderr io.Writer) int {
	sp, known := map[string]spec{"golangci": golangci, "declscope": declscope}[strings.Join(args[:min(1, len(args))], "")]
	if len(args) < 2 || !known || (args[1] != "run" && args[1] != "samples") {
		say(stderr, usageText)
		return exitUsage
	}
	flags := flag.NewFlagSet("lintrun", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "リポジトリの根")
	if flags.Parse(args[2:]) != nil {
		return exitUsage
	}
	abs, err := filepath.Abs(*root)
	if err != nil {
		return exitUsage
	}
	h := host{root: abs, binDir: filepath.Join(abs, "tools", ".bin"), out: stdout, errs: stderr}
	s := service{bins: h, repo: h, out: stdout, errs: stderr}
	if args[1] == "run" {
		return s.runModules(sp)
	}
	return s.checkSamples(sp)
}

type host struct {
	root, binDir string
	out, errs    io.Writer
}

func (h host) candidates(s spec) []string {
	var out []string
	for _, c := range []string{os.Getenv(s.envVar), filepath.Join(h.binDir, s.name)} {
		if c != "" {
			out = append(out, c)
		}
	}
	if found, err := exec.LookPath(s.name); err == nil {
		out = append(out, found)
	}
	return out
}

func (h host) probe(binary, flag string) string {
	var buf bytes.Buffer
	cmd := exec.Command(binary, flag)
	cmd.Stdout = &buf
	if err := cmd.Run(); err != nil && buf.Len() == 0 {
		return ""
	}
	return buf.String()
}

func (h host) platform() (goos, goarch string) {
	return runtime.GOOS, runtime.GOARCH
}

func (h host) installWithGo(pkg, version string) (string, error) {
	if err := os.MkdirAll(h.binDir, 0o755); err != nil {
		return "", err
	}
	cmd := exec.Command("go", "install", pkg+"@"+version)
	cmd.Env = append(os.Environ(), "GOBIN="+h.binDir)
	cmd.Stdout, cmd.Stderr = h.out, h.errs
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return filepath.Join(h.binDir, path.Base(pkg)), nil
}

func (h host) download(url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }() // WHY: 読み終えた応答の閉じる誤りは、取れた中身に関わらない
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func (h host) placeArchive(asset string, archive []byte) (string, error) {
	want := binaryName(asset)
	body, err := extract(asset, archive, want)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(h.binDir, 0o755); err != nil {
		return "", err
	}
	target := filepath.Join(h.binDir, want)
	if err := os.WriteFile(target, body, 0o755); err != nil {
		return "", err
	}
	return target, os.Chmod(target, 0o755)
}

func extract(asset string, archive []byte, want string) ([]byte, error) {
	missing := fmt.Errorf("%s に %s が無い", asset, want)
	if strings.HasSuffix(asset, ".zip") {
		z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, err
		}
		for _, f := range z.File {
			if path.Base(f.Name) == want {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer func() { _ = rc.Close() }() // WHY: 読み終えた archive の閉じる誤りは、取れた中身に関わらない
				return io.ReadAll(rc)
			}
		}
		return nil, missing
	}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, missing
		}
		if err != nil {
			return nil, err
		}
		if header.Typeflag == tar.TypeReg && path.Base(header.Name) == want {
			return io.ReadAll(tr)
		}
	}
}

func (h host) read(rel string) ([]byte, error) {
	return os.ReadFile(filepath.Join(h.root, filepath.FromSlash(rel)))
}

func (h host) modules() ([]string, error) {
	cmd := exec.Command("git", "ls-files", "-c", "-o", "--exclude-standard", "go.mod", "**/go.mod")
	cmd.Dir = h.root
	listed, err := cmd.Output()
	seen := map[string]bool{}
	for _, rel := range strings.Fields(string(listed)) {
		dir := path.Dir(rel)
		if dir == "." {
			dir = ""
		}
		if !strings.Contains("/"+rel, "/testdata/") {
			seen[dir] = true
		}
	}
	out := make([]string, 0, len(seen))
	for dir := range seen {
		out = append(out, dir)
	}
	sort.Strings(out)
	return out, err
}

func (h host) samples(dir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(h.root, filepath.FromSlash(dir)))
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, err
}

func (h host) goFiles(dir string) ([]string, error) {
	base := filepath.Join(h.root, filepath.FromSlash(dir))
	var out []string
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".go") {
			rel, relErr := filepath.Rel(base, p)
			out = append(out, filepath.ToSlash(rel))
			return relErr
		}
		return err
	})
	sort.Strings(out)
	return out, err
}

func command(binary string, args []string, config, dir, goos string) *exec.Cmd {
	argv := make([]string, len(args))
	for i, a := range args {
		argv[i] = strings.ReplaceAll(a, "{config}", config)
	}
	cmd := exec.Command(binary, argv...)
	cmd.Dir, cmd.Env = dir, os.Environ()
	if goos != "" {
		cmd.Env = append(cmd.Env, "GOOS="+goos)
	}
	return cmd
}

// WHY: アプリは CGO なしの purego で組む。渡さないと Mac では cgo の版を読み、ほかの OS では型が決まらない
func moduleEnv(module string) []string {
	if module != "apps/desktop" {
		return nil
	}
	return []string{"CGO_ENABLED=0", "GOFLAGS=-tags=purego"}
}

func (h host) run(binary string, args []string, config, module, goos string) int {
	cmd := command(binary, args, filepath.Join(h.root, filepath.FromSlash(config)), filepath.Join(h.root, filepath.FromSlash(module)), goos)
	cmd.Env = append(cmd.Env, moduleEnv(module)...)
	cmd.Stdout, cmd.Stderr = h.out, h.errs
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		return exit.ExitCode()
	case err != nil:
		return 1
	}
	return 0
}

func (h host) sample(binary string, args []string, src, config, goos string) (stdout, stderr string) {
	tmp, err := os.MkdirTemp("", "lintrun-sample-")
	if err != nil {
		return "", err.Error()
	}
	defer func() { _ = os.RemoveAll(tmp) }() // WHY: 見本の写しを消せなくても見本の判定は変えない
	work, cfg := filepath.Join(tmp, "m"), filepath.Join(tmp, "config.yml")
	if err := copyTree(filepath.Join(h.root, filepath.FromSlash(src)), work); err != nil {
		return "", err.Error()
	}
	if err := os.WriteFile(cfg, []byte(config), 0o644); err != nil {
		return "", err.Error()
	}
	var so, se bytes.Buffer
	cmd := command(binary, args, cfg, work, goos)
	cmd.Stdout, cmd.Stderr = &so, &se
	var exit *exec.ExitError
	failure := ""
	if runErr := cmd.Run(); runErr != nil && !errors.As(runErr, &exit) {
		failure = runErr.Error()
	}
	real, evalErr := filepath.EvalSymlinks(work)
	text := func(s string) string {
		if evalErr == nil {
			s = strings.ReplaceAll(s, real+"/", "")
		}
		return strings.ReplaceAll(s, work+"/", "")
	}
	return text(so.String()), text(se.String() + failure)
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		body, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), body, 0o644)
	})
}
