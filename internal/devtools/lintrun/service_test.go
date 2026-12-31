//declscope:core

package lintrun

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
)

type fakeBinaries struct {
	found       []string
	versions    map[string]string
	installErr  error
	downloadErr error
	archive     []byte
	goos, arch  string
	placed      string
	installed   string
	fetched     string
}

func (b *fakeBinaries) candidates(spec) []string        { return b.found }
func (b *fakeBinaries) probe(binary, _ string) string   { return b.versions[binary] }
func (b *fakeBinaries) platform() (goos, goarch string) { return b.goos, b.arch }
func (b *fakeBinaries) installWithGo(pkg, version string) (string, error) {
	b.installed = pkg + "@" + version
	return "/bin/installed", b.installErr
}

func (b *fakeBinaries) download(url string) ([]byte, error) {
	b.fetched = url
	return b.archive, b.downloadErr
}

func (b *fakeBinaries) placeArchive(asset string, _ []byte) (string, error) {
	b.placed = asset
	return "/bin/placed", nil
}

type fakeRepository struct {
	files    map[string]string
	mods     []string
	names    []string
	hitGo    map[string][]string
	ranWith  []string
	argsOf   [][]string
	runCode  map[string]int
	sampleOf func(src, goos string) (string, string)
}

func (r *fakeRepository) read(rel string) ([]byte, error) {
	if text, ok := r.files[rel]; ok {
		return []byte(text), nil
	}
	return nil, errors.New("無い: " + rel)
}
func (r *fakeRepository) modules() ([]string, error)           { return r.mods, nil }
func (r *fakeRepository) samples(string) ([]string, error)     { return r.names, nil }
func (r *fakeRepository) goFiles(dir string) ([]string, error) { return r.hitGo[dir], nil }
func (r *fakeRepository) run(_ string, args []string, _, module, goos string) int {
	r.argsOf = append(r.argsOf, args)
	key := module + "/" + goos
	r.ranWith = append(r.ranWith, key)
	return r.runCode[key]
}

func (r *fakeRepository) sample(_ string, args []string, src, _, goos string) (stdout, stderr string) {
	r.argsOf = append(r.argsOf, args)
	return r.sampleOf(src, goos)
}

func newService(b *fakeBinaries, r *fakeRepository) (service, *bytes.Buffer, *bytes.Buffer) {
	var out, errs bytes.Buffer
	return service{bins: b, repo: r, out: &out, errs: &errs}, &out, &errs
}

func golangciRepo() *fakeRepository {
	return &fakeRepository{files: map[string]string{"tools/golangci-lint.version": "v2.8.0\ngo1.24\n", ".golangci.yml": "gocyclo:\n  min-complexity: 18\n"}}
}

func TestEnsureUsesTheFirstCandidateWithTheRightVersion(t *testing.T) {
	b := &fakeBinaries{found: []string{"/old", "/right"}, versions: map[string]string{"/old": "version 2.7.0", "/right": "golangci-lint has version 2.8.0"}}
	svc, _, _ := newService(b, golangciRepo())
	if got, ok := svc.ensure(golangci); !ok || got != "/right" || b.installed != "" {
		t.Fatalf("%s %v", got, ok)
	}
}

func TestEnsureInstallsWithGoAndExplainsAFailure(t *testing.T) {
	b := &fakeBinaries{}
	svc, _, _ := newService(b, golangciRepo())
	if got, ok := svc.ensure(golangci); !ok || got != "/bin/installed" || b.installed != "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.8.0" {
		t.Fatalf("%s %v %s", got, ok, b.installed)
	}
	b = &fakeBinaries{installErr: errors.New("exit 1")}
	svc, _, errs := newService(b, golangciRepo())
	if _, ok := svc.ensure(golangci); ok || !strings.Contains(errs.String(), "Go 1.24 以上を入れる") || !strings.Contains(errs.String(), "GOLANGCI_LINT") {
		t.Fatalf("直し方を出す: %s", errs.String())
	}
}

func declscopeRepo(archive []byte) *fakeRepository {
	sum := sha256.Sum256(archive)
	return &fakeRepository{files: map[string]string{"tools/declscope.version": "v0.28.0\n" + hex.EncodeToString(sum[:]) + "  declscope_0.28.0_linux_amd64.tar.gz\n"}}
}

func TestEnsureChecksTheArchiveAgainstThePinnedChecksum(t *testing.T) {
	archive := []byte("archive-bytes")
	b := &fakeBinaries{goos: "linux", arch: "amd64", archive: archive}
	svc, _, _ := newService(b, declscopeRepo(archive))
	if got, ok := svc.ensure(declscope); !ok || got != "/bin/placed" || b.placed != "declscope_0.28.0_linux_amd64.tar.gz" ||
		b.fetched != "https://github.com/mpyw/declscope/releases/download/v0.28.0/declscope_0.28.0_linux_amd64.tar.gz" {
		t.Fatalf("%s %v %s %s", got, ok, b.placed, b.fetched)
	}
	b = &fakeBinaries{goos: "linux", arch: "amd64", archive: []byte("tampered")}
	svc, _, errs := newService(b, declscopeRepo(archive))
	if _, ok := svc.ensure(declscope); ok || b.placed != "" || !strings.Contains(errs.String(), "検査値が合わない") {
		t.Fatalf("差し替えられた archive は置かない: %s", errs.String())
	}
	b = &fakeBinaries{goos: "linux", arch: "riscv64"}
	svc, _, errs = newService(b, declscopeRepo(archive))
	if _, ok := svc.ensure(declscope); ok || !strings.Contains(errs.String(), "組み済みの archive が無い CPU（riscv64）") {
		t.Fatalf("%s", errs.String())
	}
	b = &fakeBinaries{goos: "darwin", arch: "arm64", archive: archive}
	svc, _, errs = newService(b, declscopeRepo(archive))
	if _, ok := svc.ensure(declscope); ok || !strings.Contains(errs.String(), "検査値が tools/declscope.version に無い") {
		t.Fatalf("検査値の表に無い archive は使わない: %s", errs.String())
	}
}

func TestRunModulesRunsEveryModuleOnEveryOSAndFailsIfAnyFailed(t *testing.T) {
	repo := golangciRepo()
	repo.mods = []string{"", "tools/gorules"}
	repo.runCode = map[string]int{"tools/gorules/windows": 1}
	b := &fakeBinaries{found: []string{"/g"}, versions: map[string]string{"/g": "version 2.8.0"}}
	svc, out, _ := newService(b, repo)
	if code := svc.runModules(golangci); code != 1 {
		t.Fatalf("1つでも落ちたら 1: %d", code)
	}
	if len(repo.ranWith) != 6 || !strings.Contains(out.String(), "== golangci-lint v2.8.0 . GOOS=darwin") || !strings.Contains(out.String(), "== golangci-lint v2.8.0 tools/gorules GOOS=windows") {
		t.Fatalf("%v\n%s", repo.ranWith, out.String())
	}
	repo.runCode = nil
	if code := svc.runModules(golangci); code != 0 {
		t.Fatalf("全部通れば 0: %d", code)
	}
}

func golangciSamples(hitOut, missOut string) *fakeRepository {
	repo := golangciRepo()
	repo.names = []string{"cyclo"}
	repo.files["tools/gorules/testdata/golangci/cyclo/expect.json"] = `{"linter":"gocyclo","text":"high complexity","support":["helper.go"]}`
	repo.hitGo = map[string][]string{"tools/gorules/testdata/golangci/cyclo/hit": {"a.go", "helper.go"}}
	repo.sampleOf = func(src, _ string) (string, string) {
		if strings.HasSuffix(src, "/hit") {
			return hitOut, ""
		}
		return missOut, ""
	}
	return repo
}

// WHY: 別の lint と重なって終了コード 1 になると、エンジンは違反と読む
func TestGolangciWaitsForAnotherRunInsteadOfFailing(t *testing.T) {
	repo := golangciSamples("a.go:1:1: high complexity (gocyclo)\n", "0 issues.\n")
	repo.mods = []string{""}
	b := &fakeBinaries{found: []string{"/g"}, versions: map[string]string{"/g": "version 2.8.0"}}
	svc, out, _ := newService(b, repo)
	if svc.runModules(golangci) != 0 || svc.checkSamples(golangci) != 0 {
		t.Fatalf("%s", out.String())
	}
	if len(repo.argsOf) == 0 {
		t.Fatal("golangci-lint を1度も起こしていない")
	}
	for _, args := range repo.argsOf {
		if !slices.Contains(args, "--allow-serial-runners") {
			t.Fatalf("順番を待たずに起こしている: %v", args)
		}
	}
}

func TestCheckSamplesPassesWhenHitStopsAndMissDoesNot(t *testing.T) {
	repo := golangciSamples("a.go:1:1: high complexity (gocyclo)\n", "0 issues.\n")
	b := &fakeBinaries{found: []string{"/g"}, versions: map[string]string{"/g": "version 2.8.0"}}
	svc, out, _ := newService(b, repo)
	if code := svc.checkSamples(golangci); code != 0 || !strings.Contains(out.String(), "golangci-lint の見本 1 組、問題 0 件") {
		t.Fatalf("%d\n%s", code, out.String())
	}
}

func TestCheckSamplesNamesABrokenCheck(t *testing.T) {
	cases := map[string][2]string{
		"hit の出力に「high complexity」が無い":    {"nothing", "0 issues."},
		"hit/a.go が gocyclo で止まらない":       {"b.go:1:1: high complexity (gocyclo)\n", "0 issues."},
		"miss が gocyclo で止まった（GOOS=None）": {"a.go:1:1: high complexity (gocyclo)\n", "x.go:1:1: bad (gocyclo)"},
	}
	for want, outputs := range cases {
		svc, out, _ := newService(&fakeBinaries{found: []string{"/g"}, versions: map[string]string{"/g": "version 2.8.0"}}, golangciSamples(outputs[0], outputs[1]))
		if code := svc.checkSamples(golangci); code != 1 || !strings.Contains(out.String(), want) {
			t.Fatalf("%q が無い（%d）\n%s", want, code, out.String())
		}
	}
}

func TestCheckSamplesReadsTheDeclscopeJSON(t *testing.T) {
	repo := &fakeRepository{files: map[string]string{
		"tools/declscope.version": "v0.28.0\n", ".declscope.yaml": "rules: {}\n",
		"tools/gorules/testdata/declscope/boundary/expect.json": `{"rule":"boundary","text":"private to namespace"}`,
	}, names: []string{"boundary"}, hitGo: map[string][]string{"tools/gorules/testdata/declscope/boundary/hit": {"email.go"}}}
	hit := `{"p":{"declscope":[{"category":"boundary","message":"func f is private to namespace x","posn":"email.go:5:6","related":[{"posn":"user.go:3:4"}]}]}}`
	repo.sampleOf = func(src, _ string) (string, string) {
		if strings.HasSuffix(src, "/hit") {
			return hit, ""
		}
		return "{}", ""
	}
	b := &fakeBinaries{found: []string{"/d"}, versions: map[string]string{"/d": "version 0.28.0"}}
	svc, out, _ := newService(b, repo)
	if code := svc.checkSamples(declscope); code != 0 || !strings.Contains(out.String(), "declscope の見本 1 組、問題 0 件") {
		t.Fatalf("%d\n%s", code, out.String())
	}
	repo.sampleOf = func(src, _ string) (string, string) { return "not json", "stderr text" }
	if code := svc.checkSamples(declscope); code != 1 || !strings.Contains(out.String(), "hit を読めない") {
		t.Fatalf("読めない出力は誤りにする: %d", code)
	}
}
