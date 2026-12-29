// WHY: gen --check は契約から作る表だけを見るので、片方の版だけの直しはここで止めないと残る。
package gen

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

type readmePair struct {
	enPath, jaPath string
	// WHY: 先頭の字をそのまま比べないと、前後の空行が消えてリンクが字のまま表示されても通る。
	enHead, jaHead string
	badge          bool
}

const readmePairRecord = "internal/devtools/gen/testdata/readme_pair.sha256"

const readmePairNpmJa = "https://github.com/sogengineer/improvement-loop-skills/blob/main/packaging/npm/README.ja.md"

//declscope:shared
var readmePairs = []readmePair{
	{
		enPath: "README.md", jaPath: "README.ja.md", badge: true,
		enHead: "<div align=\"center\">\n\nEnglish | [日本語](README.ja.md)\n\n",
		jaHead: "<div align=\"center\">\n\n[English](README.md) | 日本語\n\n",
	},
	{
		enPath: "packaging/npm/README.md", jaPath: "packaging/npm/README.ja.md",
		enHead: "# improvement-loop\n\nEnglish | [日本語](" + readmePairNpmJa + ")\n\n",
		jaHead: "# improvement-loop\n\n[English](README.md) | 日本語\n\n",
	},
}

var readmePairUpdate = flag.Bool("update", false, "README の控えを今の中身で書き直す")

var readmePairBadge = regexp.MustCompile(`(!\[[^\]\n]*?)(\d+\.\d+\.\d+)(\]\(https://img\.shields\.io/badge/[^-/\n]+-)(\d+\.\d+\.\d+)-`)

// WHY: 版を上げるたびに控えを書き直さなくて済むように、バッジの番号は伏せてから取る。
func readmePairSum(text string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(readmePairBadge.ReplaceAllString(text, "${1}*${3}*-"))))
}

//declscope:shared
func readmePairCompare(p readmePair, en, ja, version string) []string {
	data, err := os.ReadFile("../../../" + readmePairRecord)
	if err != nil {
		return []string{"控えが読めない: " + err.Error()}
	}
	out := readmePairShape(p, en, ja, version)
	for _, v := range []struct{ path, text, other string }{{p.enPath, en, p.jaPath}, {p.jaPath, ja, p.enPath}} {
		if !strings.Contains("\n"+string(data), "\n"+readmePairSum(v.text)+"  "+v.path+"\n") {
			out = append(out, fmt.Sprintf("%s が控えと違う。%s も合わせてから、go test ./internal/devtools/gen -run TestReadmeVersionsStayInStep -update を流す", v.path, v.other))
		}
	}
	return out
}

// WHY: 控えを書き直しても、版への行き来とバッジの番号は壊れたまま通さない。
func readmePairShape(p readmePair, en, ja, version string) []string {
	var out []string
	for _, v := range []struct{ path, text, head string }{{p.enPath, en, p.enHead}, {p.jaPath, ja, p.jaHead}} {
		if !strings.HasPrefix(v.text, v.head) {
			out = append(out, fmt.Sprintf("%s: もう一方の版へのリンクが決まった形でない。先頭を %q にする", v.path, v.head))
		}
		if !p.badge {
			continue
		}
		found := readmePairBadge.FindAllStringSubmatch(v.text, -1)
		ok := len(found) > 0
		for _, m := range found {
			ok = ok && m[2] == version && m[4] == version
		}
		if !ok {
			out = append(out, fmt.Sprintf("%s: 版のバッジが plugin.json の %s と違う", v.path, version))
		}
	}
	return out
}

//declscope:shared
func readmePairRead(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile("../../../" + rel)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestReadmeBadgeNumberIsNotRecorded(t *testing.T) {
	const badge = "![v 1.2.3](https://img.shields.io/badge/version-1.2.3-green)\n"
	if readmePairSum(badge) != readmePairSum(strings.ReplaceAll(badge, "1.2.3", "1.3.0")) {
		t.Error("版を上げただけで控えと違ってしまう")
	}
	if readmePairSum(badge) == readmePairSum(strings.Replace(badge, "green", "red", 1)) {
		t.Error("番号でない所の違いが伏せられている")
	}
}

func TestReadmeVersionsStayInStep(t *testing.T) {
	if *readmePairUpdate {
		var record []string
		for _, p := range readmePairs {
			for _, path := range []string{p.enPath, p.jaPath} {
				record = append(record, fmt.Sprintf("%s  %s\n", readmePairSum(readmePairRead(t, path)), path))
			}
		}
		if err := os.WriteFile("../../../"+readmePairRecord, []byte(strings.Join(record, "")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	version := readmePairGuardVersion(t)
	for _, p := range readmePairs {
		for _, msg := range readmePairCompare(p, readmePairRead(t, p.enPath), readmePairRead(t, p.jaPath), version) {
			t.Error(msg)
		}
	}
}
