//declscope:core

package lintrun

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
)

type binaries interface {
	candidates(s spec) []string
	probe(binary, flag string) string
	platform() (goos, goarch string)
	installWithGo(pkg, version string) (path string, err error)
	download(url string) ([]byte, error)
	placeArchive(asset string, archive []byte) (path string, err error)
}

type repository interface {
	read(rel string) ([]byte, error)
	modules() ([]string, error)
	samples(dir string) ([]string, error)
	goFiles(dir string) ([]string, error)
	run(binary string, args []string, config, module, goos string) int
	sample(binary string, args []string, src, config, goos string) (stdout, stderr string)
}

type service struct {
	bins      binaries
	repo      repository
	out, errs io.Writer
}

type expectation struct {
	Linter  string   `json:"linter"`
	Rule    string   `json:"rule"`
	Text    string   `json:"text"`
	Support []string `json:"support"`
	Real    bool     `json:"real"`
	MultiOS bool     `json:"multi_os"`
}

func say(w io.Writer, text string) {
	_, _ = fmt.Fprintln(w, text) // WHY: 出力先に書けないときは知らせる先が無く、終了コードで伝える
}

func (s service) pinned(sp spec) (pinned, error) {
	text, err := s.repo.read(sp.versionFile)
	if err != nil {
		return pinned{}, fmt.Errorf("%s を読めない: %w", sp.versionFile, err)
	}
	return parsePinned(sp, string(text))
}

func (s service) ensure(sp spec) (binary string, ok bool) {
	p, err := s.pinned(sp)
	if err != nil {
		say(s.errs, err.Error())
		return "", false
	}
	for _, candidate := range s.bins.candidates(sp) {
		if versionIn(s.bins.probe(candidate, sp.versionFlag())) == p.bare() {
			return candidate, true
		}
	}
	if sp.byGo {
		installed, err := s.bins.installWithGo(sp.goPackage, p.version)
		if err != nil {
			need := p.requirement
			if need == "" {
				need = "（版ファイルの2行目に無い）"
			}
			say(s.errs, fmt.Sprintf("%s %s を入れられなかった（%s）。\n直し方: ① Go %s 以上を入れる（Go 1.21 以降なら GOTOOLCHAIN=auto の既定で足りない版を自動で取る。GOTOOLCHAIN=local にしていれば外す）。"+
				"② 同じ版（%s）の %s を別に入れ、環境変数 %s にその場所を渡す。", sp.name, p.version, err, need, p.version, sp.name, sp.envVar))
			return "", false
		}
		return installed, true
	}
	return s.installArchive(sp, p)
}

func (s service) installArchive(sp spec, p pinned) (string, bool) {
	goos, goarch := s.bins.platform()
	asset, supported := assetName(p, goos, goarch)
	if !supported {
		say(s.errs, fmt.Sprintf("declscope の組み済みの archive が無い CPU（%s）。環境変数 %s に同じ版の場所を渡す", goarch, sp.envVar))
		return "", false
	}
	archive, err := s.bins.download(fmt.Sprintf(sp.releaseURL, p.version, asset))
	if err != nil {
		say(s.errs, fmt.Sprintf("%s %s を取れなかった（%s）。同じ版を別に入れ、環境変数 %s にその場所を渡す", sp.name, p.version, err, sp.envVar))
		return "", false
	}
	want, known := p.checksums[asset]
	sum := sha256.Sum256(archive)
	switch got := hex.EncodeToString(sum[:]); {
	case !known:
		say(s.errs, fmt.Sprintf("%s の検査値が %s に無い", asset, sp.versionFile))
		return "", false
	case got != want:
		say(s.errs, fmt.Sprintf("%s の検査値が合わない（期待 %s、実際 %s）。取り直すか、版のファイルを確かめる", asset, want, got))
		return "", false
	}
	placed, err := s.bins.placeArchive(asset, archive)
	if err != nil {
		say(s.errs, err.Error())
		return "", false
	}
	return placed, true
}

func (s service) runModules(sp spec) int {
	binary, ok := s.ensure(sp)
	if !ok {
		return 1
	}
	p, err := s.pinned(sp)
	modules, modErr := s.repo.modules()
	if err != nil || modErr != nil {
		say(s.errs, fmt.Sprint(err, modErr))
		return 1
	}
	failed := 0
	for _, module := range modules {
		for _, goos := range platforms {
			shown := module
			if shown == "" {
				shown = "."
			}
			say(s.out, fmt.Sprintf("== %s %s %s GOOS=%s", sp.name, p.version, shown, goos))
			if code := s.repo.run(binary, sp.runArgs("{config}"), sp.configFile, module, goos); code != 0 {
				failed = 1
			}
		}
	}
	return failed
}

func (s service) checkSamples(sp spec) int {
	binary, ok := s.ensure(sp)
	if !ok {
		return 1
	}
	config, err := s.repo.read(sp.configFile)
	names, namesErr := s.repo.samples(sp.samplesDir)
	if err != nil || namesErr != nil {
		say(s.errs, fmt.Sprint(err, namesErr))
		return 1
	}
	var problems []string
	for _, name := range names {
		found, err := s.checkSample(sp, binary, string(config), name)
		if err != nil {
			found = []string{fmt.Sprintf("%s: %s", name, err)}
		}
		problems = append(problems, found...)
	}
	for _, p := range problems {
		say(s.out, p)
	}
	say(s.out, fmt.Sprintf("%s の見本 %d 組、問題 %d 件", sp.name, len(names), len(problems)))
	if len(problems) > 0 {
		return 1
	}
	return 0
}

func (s service) checkSample(sp spec, binary, config, name string) ([]string, error) {
	base := path.Join(sp.samplesDir, name)
	raw, err := s.repo.read(path.Join(base, "expect.json"))
	if err != nil {
		return nil, err
	}
	var expect expectation
	if err := json.Unmarshal(raw, &expect); err != nil {
		return nil, err
	}
	hits, err := s.repo.goFiles(path.Join(base, "hit"))
	if err != nil {
		return nil, err
	}
	if sp.byGo {
		return s.checkGolangci(binary, sampleConfig(config, expect.Real), name, base, expect, hits), nil
	}
	return s.checkDeclscope(binary, config, name, base, expect, hits), nil
}

func unfired(name, linter, shown string, hits []string, fired map[string]bool, expect expectation) []string {
	var problems []string
	for _, rel := range hits {
		if !fired[rel] && !slices.Contains(expect.Support, rel) {
			problems = append(problems, fmt.Sprintf("%s: hit/%s が %s で止まらない（検査が壊れているか、抜け道がある）\n%s", name, rel, linter, shown))
		}
	}
	return problems
}

func (s service) checkGolangci(binary, config, name, base string, expect expectation, hits []string) []string {
	args := []string{"run", "--config", "{config}", "--enable-only", expect.Linter, "./..."}
	if expect.Linter == "gofmt" || expect.Linter == "goimports" {
		args = []string{"run", "--config", "{config}", "--default", "none", "./..."}
	}
	oses := []string{""}
	if expect.MultiOS {
		oses = platforms
	}
	run := func(src, goos string) string {
		stdout, stderr := s.repo.sample(binary, args, src, config, goos)
		return stdout + stderr
	}
	hit := ""
	for _, goos := range oses {
		hit += run(path.Join(base, "hit"), goos)
	}
	var problems []string
	if !strings.Contains(hit, expect.Text) {
		problems = append(problems, fmt.Sprintf("%s: hit の出力に「%s」が無い\n%s", name, expect.Text, hit))
	}
	problems = append(problems, unfired(name, expect.Linter, hit, hits, hitFiles(hit, expect.Linter), expect)...)
	for _, goos := range oses {
		if miss := run(path.Join(base, "miss"), goos); !strings.Contains(miss, "0 issues") {
			shown := "None"
			if goos != "" {
				shown = goos
			}
			problems = append(problems, fmt.Sprintf("%s: miss が %s で止まった（GOOS=%s）\n%s", name, expect.Linter, shown, miss))
		}
	}
	return problems
}

type diagnostic struct {
	Category string `json:"category"`
	Message  string `json:"message"`
	Posn     string `json:"posn"`
	Related  []struct {
		Posn string `json:"posn"`
	} `json:"related"`
}

func (s service) lintDeclscope(binary, config, src string) (found []diagnostic, problems []string) {
	stdout, stderr := s.repo.sample(binary, []string{"-config", "{config}", "-json", "./..."}, src, config, "")
	output := stdout
	if strings.TrimSpace(output) == "" {
		output = "{}"
	}
	var packages map[string]map[string]json.RawMessage
	if err := json.Unmarshal([]byte(output), &packages); err != nil {
		return nil, []string{stdout + stderr}
	}
	for _, analyzers := range packages {
		for _, raw := range analyzers {
			var list []diagnostic
			if json.Unmarshal(raw, &list) == nil {
				found = append(found, list...)
			} else {
				problems = append(problems, strings.Trim(string(raw), `"`))
			}
		}
	}
	if strings.TrimSpace(stderr) != "" {
		problems = append(problems, stderr)
	}
	return found, problems
}

func shownDiagnostics(found []diagnostic, problems []string) string {
	lines := append([]string(nil), problems...)
	for _, d := range found {
		lines = append(lines, fmt.Sprintf("%s: %s", d.Category, d.Message))
	}
	return strings.Join(lines, "\n")
}

func (s service) checkDeclscope(binary, config, name, base string, expect expectation, hits []string) []string {
	var problems []string
	found, errs := s.lintDeclscope(binary, config, path.Join(base, "hit"))
	shown := shownDiagnostics(found, errs)
	if len(errs) > 0 {
		problems = append(problems, fmt.Sprintf("%s: hit を読めない\n%s", name, shown))
	}
	matched := false
	fired := map[string]bool{}
	for _, d := range found {
		if d.Category != expect.Rule {
			continue
		}
		matched = matched || strings.Contains(d.Message, expect.Text)
		positions := make([]string, 0, len(d.Related)+1)
		positions = append(positions, d.Posn)
		for _, r := range d.Related {
			positions = append(positions, r.Posn)
		}
		for _, posn := range positions {
			if i := strings.LastIndex(posn, ":"); i >= 0 {
				if j := strings.LastIndex(posn[:i], ":"); j >= 0 {
					posn = posn[:j]
				}
			}
			fired[posn] = true
		}
	}
	if !matched {
		problems = append(problems, fmt.Sprintf("%s: hit に %s の「%s」が無い\n%s", name, expect.Rule, expect.Text, shown))
	}
	problems = append(problems, unfired(name, expect.Rule, shown, hits, fired, expect)...)
	if missFound, missErrs := s.lintDeclscope(binary, config, path.Join(base, "miss")); len(missFound) > 0 || len(missErrs) > 0 {
		problems = append(problems, fmt.Sprintf("%s: miss が止まった\n%s", name, shownDiagnostics(missFound, missErrs)))
	}
	return problems
}
