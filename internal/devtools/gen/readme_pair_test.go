// WHY: gen --check は契約から作る表だけを見るので、人が書く2つの版のずれはここで比べないと残る。
package gen

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

type readmePair struct {
	enPath, jaPath string
	toJa, toEn     string
	jaOnly         []string
	alias          map[string]string
	badge          bool
}

type readmeSection struct {
	level  int
	title  string
	prose  []string
	fences []readmeFence
}

type readmeFence struct {
	lang  string
	lines []string
}

const readmeRepo = "https://github.com/sogengineer/improvement-loop-skills"

var readmePairs = []readmePair{
	{
		enPath: "README.md", jaPath: "README.ja.md", toJa: "README.ja.md", toEn: "README.md", badge: true,
		jaOnly: []string{"docs/images/hero-light.png", "docs/images/hero-dark.png"},
	},
	{
		enPath: "packaging/npm/README.md", jaPath: "packaging/npm/README.ja.md",
		toJa: readmeRepo + "/blob/main/packaging/npm/README.ja.md", toEn: "README.md",
		alias: map[string]string{readmeRepo + "#readme": "使い方", readmeRepo + "/blob/main/README.ja.md": "使い方"},
	},
}

var (
	readmeHeading = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	readmeCode    = regexp.MustCompile("`[^`]+`")
	readmeMDLink  = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	readmeAttr    = regexp.MustCompile(`(?:src|srcset|href)="([^"]*)"`)
	readmeBare    = regexp.MustCompile(`https?://[^\s)<>"]+`)
	readmeAlt     = regexp.MustCompile(`<[^>]*?\salt="([^"]*)"[^>]*>`)
	readmeTag     = regexp.MustCompile(`</?[a-zA-Z][^>]*>`)
	readmeNumber  = regexp.MustCompile(`\d+`)
	readmeBadge   = regexp.MustCompile(`img\.shields\.io/badge/[^-/]+-(\d+\.\d+\.\d+)-`)
	readmeItem    = regexp.MustCompile(`^\s*(?:[-*+]|\d+\.)\s`)
	readmeVaries  = regexp.MustCompile(`<[^<>]*>|"[^"]*"|'[^']*'`)
	readmeLabels  = regexp.MustCompile(`"[^"]*"|\|[^|]*\|`)
	readmeAllowed = strings.NewReplacer("日本語", "", "進捗", "", "あなたの対応待ち", "", "追加で指定する", "", "マージと完了", "")
)

func readmeSections(text string) []readmeSection {
	out := []readmeSection{{title: "冒頭"}}
	var open *readmeFence
	for _, line := range strings.Split(text, "\n") {
		cur := &out[len(out)-1]
		mark, isMark := strings.CutPrefix(strings.TrimSpace(line), "```")
		switch {
		case isMark && open == nil:
			open = &readmeFence{lang: mark}
		case isMark:
			cur.fences, open = append(cur.fences, *open), nil
		case open != nil:
			open.lines = append(open.lines, line)
		case readmeHeading.MatchString(line):
			m := readmeHeading.FindStringSubmatch(line)
			out = append(out, readmeSection{level: len(m[1]), title: m[2], prose: []string{m[2]}})
		default:
			cur.prose = append(cur.prose, line)
		}
	}
	return out
}

func readmeFences(s readmeSection) []string {
	var out []string
	for _, f := range s.fences {
		body := strings.Join(f.lines, "\n")
		switch f.lang {
		case "bash", "sh":
			body = readmeVaries.ReplaceAllString(body, "…")
		case "mermaid":
			body = readmeLabels.ReplaceAllString(body, "…")
		case "text":
			body = fmt.Sprintf("%d行", len(f.lines))
		}
		out = append(out, f.lang+": "+body)
	}
	return out
}

func readmeTables(s readmeSection) []string {
	var out []string
	rows, cols := 0, 0
	for _, line := range append(slices.Clone(s.prose), "") {
		row := strings.TrimSpace(line)
		if strings.HasPrefix(row, "|") {
			rows, cols = rows+1, max(cols, strings.Count(row, "|")-strings.Count(row, `\|`)-1)
		} else if rows > 0 {
			out = append(out, fmt.Sprintf("%d行%d列", rows, cols))
			rows, cols = 0, 0
		}
	}
	return out
}

func readmeItems(s readmeSection) []string {
	n := 0
	for _, line := range s.prose {
		if readmeItem.MatchString(line) {
			n++
		}
	}
	return []string{strconv.Itoa(n)}
}

func readmeCodes(s readmeSection) []string {
	var out []string
	for _, c := range readmeCode.FindAllString(strings.Join(s.prose, "\n"), -1) {
		out = append(out, readmeVaries.ReplaceAllString(c, "…"))
	}
	slices.Sort(out)
	return out
}

func readmeDestinations(text string) []string {
	text = readmeCode.ReplaceAllString(text, "")
	var out []string
	for _, re := range []*regexp.Regexp{readmeMDLink, readmeAttr} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			out = append(out, m[1])
		}
		text = re.ReplaceAllString(text, "")
	}
	return append(out, readmeBare.FindAllString(text, -1)...)
}

func readmeLinks(s readmeSection, p readmePair, self string) []string {
	var out []string
	for _, d := range readmeDestinations(strings.Join(s.prose, "\n")) {
		if d == self || strings.HasPrefix(d, "#") || strings.HasPrefix(d, "https://img.shields.io/") || slices.Contains(p.jaOnly, d) {
			continue
		}
		if a, ok := p.alias[d]; ok {
			d = a
		}
		out = append(out, d)
	}
	slices.Sort(out)
	return out
}

func readmeNumbers(s readmeSection) []string {
	text := readmeCode.ReplaceAllString(strings.Join(s.prose, "\n"), "")
	text = readmeMDLink.ReplaceAllString(text, "]")
	text = readmeAlt.ReplaceAllString(text, " $1 ")
	text = readmeBare.ReplaceAllString(readmeTag.ReplaceAllString(text, ""), "")
	var out []string
	for _, n := range readmeNumber.FindAllString(text, -1) {
		if v, err := strconv.Atoi(n); err != nil || v >= 2 {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

func readmeSlug(title string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r):
			return unicode.ToLower(r)
		}
		return -1
	}, title)
}

func readmeAnchors(s readmeSection, all []readmeSection) []string {
	var out []string
	for _, d := range readmeDestinations(strings.Join(s.prose, "\n")) {
		anchor, ok := strings.CutPrefix(d, "#")
		if !ok {
			continue
		}
		at := slices.IndexFunc(all[1:], func(h readmeSection) bool { return readmeSlug(h.title) == anchor })
		if at < 0 {
			out = append(out, "無い見出し "+d)
			continue
		}
		out = append(out, fmt.Sprintf("%d番目の見出し", at+1))
	}
	slices.Sort(out)
	return out
}

func readmeOutline(all []readmeSection) []string {
	var out []string
	for _, s := range all[1:] {
		out = append(out, strings.Repeat("#", s.level)+" "+s.title)
	}
	return out
}

func readmeCompare(p readmePair, en, ja, version string) []string {
	var out []string
	fail := func(file, section, what string, a, b any) {
		out = append(out, fmt.Sprintf("%s: 節「%s」の%s が違う: 英語 %q / 日本語 %q", file, section, what, a, b))
	}
	for _, v := range []struct{ path, text, to string }{{p.enPath, en, p.toJa}, {p.jaPath, ja, p.toEn}} {
		if !slices.Contains(readmeDestinations(v.text), v.to) {
			out = append(out, v.path+": もう一方の版へのリンクが無い: "+v.to)
		}
		if m := readmeBadge.FindStringSubmatch(v.text); p.badge && (m == nil || m[1] != version) {
			out = append(out, fmt.Sprintf("%s: 版のバッジが plugin.json の %s と違う: %q", v.path, version, m))
		}
	}
	for i, line := range strings.Split(en, "\n") {
		line = readmeBare.ReplaceAllString(readmeAttr.ReplaceAllString(readmeMDLink.ReplaceAllString(line, "]"), ""), "")
		if strings.IndexFunc(readmeAllowed.Replace(line), func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Han) }) >= 0 {
			out = append(out, fmt.Sprintf("%s:%d: 英語の版に日本語が残っている: %s", p.enPath, i+1, line))
		}
	}
	a, b := readmeSections(en), readmeSections(ja)
	depth := func(x, y readmeSection) bool { return x.level == y.level }
	if !slices.EqualFunc(a, b, depth) {
		at := 0
		for at < min(len(a), len(b))-1 && depth(a[at], b[at]) {
			at++
		}
		fail(p.enPath+" と "+p.jaPath, a[at].title, "あたりから、見出しの数か深さ", readmeOutline(a), readmeOutline(b))
		return out
	}
	for i := range a {
		for _, c := range []struct {
			what   string
			en, ja []string
		}{
			{"コマンド・図・囲み", readmeFences(a[i]), readmeFences(b[i])},
			{"表", readmeTables(a[i]), readmeTables(b[i])},
			{"箇条の数", readmeItems(a[i]), readmeItems(b[i])},
			{"コードの字", readmeCodes(a[i]), readmeCodes(b[i])},
			{"リンクの行き先", readmeLinks(a[i], p, p.toJa), readmeLinks(b[i], p, p.toEn)},
			{"ページの中のリンク", readmeAnchors(a[i], a), readmeAnchors(b[i], b)},
			{"数", readmeNumbers(a[i]), readmeNumbers(b[i])},
		} {
			broken := slices.ContainsFunc(append(slices.Clone(c.en), c.ja...), func(v string) bool { return strings.HasPrefix(v, "無い見出し") })
			if broken || !slices.Equal(c.en, c.ja) {
				fail(p.enPath+" と "+p.jaPath, a[i].title+" / "+b[i].title, c.what, c.en, c.ja)
			}
		}
	}
	return out
}

func readmeRead(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile("../../../" + rel)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestReadmeVersionsStayInStep(t *testing.T) {
	var plugin struct{ Version string }
	if err := json.Unmarshal([]byte(readmeRead(t, ".claude-plugin/plugin.json")), &plugin); err != nil {
		t.Fatal(err)
	}
	for _, p := range readmePairs {
		for _, msg := range readmeCompare(p, readmeRead(t, p.enPath), readmeRead(t, p.jaPath), plugin.Version) {
			t.Error(msg)
		}
	}
}

func TestReadmeDriftIsReported(t *testing.T) {
	const en = `English | [日本語](ja.md)
![v](https://img.shields.io/badge/version-1.2.3-green)
[Use](#use)
## Use
Up to 3 times. See [doc](doc.md).
` + "```bash\ntool run \"<text>\"\n```" + `
| Limit | Value |
|---|---|
| time | 90 |
## End
`
	const ja = `[English](en.md) | 日本語
![版](https://img.shields.io/badge/版-1.2.3-green)
[使う](#使う)
## 使う
3回まで。[文書](doc.md)を見る。
` + "```bash\ntool run \"<文>\"\n```" + `
| 上限 | 値 |
|---|---|
| 時間 | 90 |
## 終わり
`
	pair := readmePair{enPath: "en.md", jaPath: "ja.md", toJa: "ja.md", toEn: "en.md", badge: true}
	if got := readmeCompare(pair, en, ja, "1.2.3"); len(got) != 0 {
		t.Fatalf("そろった組は通る: %q", got)
	}
	for name, c := range map[string]struct{ old, new, want string }{
		"節を消す":            {"## End\n", "", "見出し"},
		"コマンドを変える":        {"tool run", "tool walk", "コマンド"},
		"表の行を足す":          {"| time | 90 |\n", "| time | 90 |\n| size | |\n", "表"},
		"リンクを変える":         {"(doc.md)", "(other.md)", "リンクの行き先"},
		"上限の数を変える":        {"| 90 |", "| 60 |", "数"},
		"コードの字を足す":        {"Up to", "`x` up to", "コードの字"},
		"箇条を足す":           {"## End\n", "- more\n## End\n", "箇条"},
		"無い見出しを指す":        {"(#use)", "(#gone)", "無い見出し"},
		"版のバッジを古くする":      {"version-1.2.3", "version-1.2.2", "版のバッジ"},
		"英語の版に日本語の文を残す":   {"See", "詳しくは", "日本語が残っている"},
		"もう一方へのリンクを落とす":   {"(ja.md)", "", "版へのリンクが無い"},
		"図やコマンドの囲みを足しただけ": {"## End\n", "```text\nx\n```\n## End\n", "囲み"},
	} {
		got := strings.Join(readmeCompare(pair, strings.Replace(en, c.old, c.new, 1), ja, "1.2.3"), "\n")
		if !strings.Contains(got, c.want) {
			t.Errorf("%s は %q を出して落ちる: %q", name, c.want, got)
		}
	}
}
