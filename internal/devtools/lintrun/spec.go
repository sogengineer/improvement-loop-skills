//declscope:core

package lintrun

import (
	"fmt"
	"regexp"
	"strings"
)

type spec struct {
	name, envVar, versionFile, configFile, samplesDir string
	goPackage, releaseURL                             string
	byGo                                              bool
}

var (
	golangci = spec{
		name: "golangci-lint", envVar: "GOLANGCI_LINT", versionFile: "tools/golangci-lint.version", configFile: ".golangci.yml",
		samplesDir: "tools/gorules/testdata/golangci", goPackage: "github.com/golangci/golangci-lint/v2/cmd/golangci-lint", byGo: true,
	}
	declscope = spec{
		name: "declscope", envVar: "DECLSCOPE", versionFile: "tools/declscope.version", configFile: ".declscope.yaml",
		samplesDir: "tools/gorules/testdata/declscope", releaseURL: "https://github.com/mpyw/declscope/releases/download/%s/%s",
	}
	platforms      = []string{"darwin", "linux", "windows"}
	versionPattern = regexp.MustCompile(`version v?(\d+\.\d+\.\d+)`)
	thresholds     = []struct {
		pattern *regexp.Regexp
		replace string
	}{
		{regexp.MustCompile(`(gocyclo:\n\s+min-complexity: )\d+`), "${1}4"},
		{regexp.MustCompile(`(gocognit:\n\s+min-complexity: )\d+`), "${1}3"},
		{regexp.MustCompile(`(nestif:\n\s+min-complexity: )\d+`), "${1}2"},
		{regexp.MustCompile(`(funlen:\n\s+lines: )\d+(\n\s+statements: )\d+`), "${1}8${2}6"},
		{regexp.MustCompile(`(name: argument-limit\n\s+arguments: \[)\d+`), "${1}3"},
		{regexp.MustCompile(`(name: max-control-nesting\n\s+arguments: \[)\d+`), "${1}2"},
	}
)

func (s spec) versionFlag() string {
	if s.byGo {
		return "--version"
	}
	return "-V=full"
}

// WHY: 待たせないと、別の golangci-lint と重なった回が違反の無いまま終了コード 1 になる
func golangciArgs(config string, rest ...string) []string {
	return append([]string{"run", "--allow-serial-runners", "--config", config}, rest...)
}

func (s spec) runArgs(config string) []string {
	if s.byGo {
		return golangciArgs(config, "./...")
	}
	return []string{"-config", config, "./..."}
}

type pinned struct {
	version     string
	requirement string
	checksums   map[string]string
}

func (p pinned) bare() string { return strings.TrimPrefix(p.version, "v") }

func parsePinned(s spec, text string) (pinned, error) {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if s.byGo {
		lines = strings.Fields(text)
	}
	if len(lines) == 0 {
		return pinned{}, fmt.Errorf("%s に版が無い", s.versionFile)
	}
	out := pinned{version: lines[0], checksums: map[string]string{}}
	for _, line := range lines[1:] {
		parts := strings.Fields(line)
		switch {
		case s.byGo:
			out.requirement = strings.TrimPrefix(lines[1], "go")
		case len(parts) != 2:
			return pinned{}, fmt.Errorf("%s の検査値の行が読めない: %s", s.versionFile, line)
		default:
			out.checksums[parts[1]] = parts[0]
		}
	}
	return out, nil
}

func versionIn(output string) string {
	if m := versionPattern.FindStringSubmatch(output); m != nil {
		return m[1]
	}
	return ""
}

func assetName(p pinned, goos, goarch string) (string, bool) {
	if goarch != "amd64" && goarch != "arm64" {
		return "", false
	}
	ext := "tar.gz"
	if goos == "windows" {
		ext = "zip"
	}
	return fmt.Sprintf("declscope_%s_%s_%s.%s", p.bare(), goos, goarch, ext), true
}

func binaryName(asset string) string {
	if strings.HasSuffix(asset, ".zip") {
		return "declscope.exe"
	}
	return "declscope"
}

func sampleConfig(text string, real bool) string {
	for _, t := range thresholds {
		if !real {
			text = t.pattern.ReplaceAllString(text, t.replace)
		}
	}
	return text
}

func hitFiles(output, linter string) map[string]bool {
	pattern := regexp.MustCompile(`(?m)^(\S+\.go):\d+:\d+: .*\(` + regexp.QuoteMeta(linter) + `\)$`)
	out := map[string]bool{}
	for _, m := range pattern.FindAllStringSubmatch(output, -1) {
		out[strings.TrimPrefix(m[1], "m/")] = true
	}
	return out
}
