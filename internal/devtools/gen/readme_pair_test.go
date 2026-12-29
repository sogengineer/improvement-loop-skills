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
	enUse, jaUse   string
	enOnly         string
	badge          bool
}

type readmePairSection struct {
	level  int
	title  string
	prose  []string
	fences []readmePairFence
}

type readmePairFence struct {
	lang  string
	lines []string
}

const readmePairRepo = "https://github.com/sogengineer/improvement-loop-skills"

//declscope:shared
var readmePairs = []readmePair{
	{
		enPath: "README.md", jaPath: "README.ja.md", toJa: "README.ja.md", toEn: "README.md", badge: true,
		jaOnly: []string{"docs/images/hero-light.png", "docs/images/hero-dark.png"},
	},
	{
		enPath: "packaging/npm/README.md", jaPath: "packaging/npm/README.ja.md",
		toJa: readmePairRepo + "/blob/main/packaging/npm/README.ja.md", toEn: "README.md",
		enUse: readmePairRepo + "#readme", jaUse: readmePairRepo + "/blob/main/README.ja.md",
		// WHY: 日本語の版は main の文のまま残すので、英語の版だけの条件は比べる前に外す。
		enOnly: "Node.js 18 or later",
	},
}

const readmePairTarget = `\(\s*<?([^)\s>]+)>?(\s+(?:"[^"]*"|'[^']*'|\([^()]*\)))?\s*\)`

var (
	readmePairHeading = regexp.MustCompile(`^ {0,3}(#{1,6})\s+(.*)$`)
	readmePairCode    = regexp.MustCompile("`[^`]+`")
	// WHY: 閉じ括弧まで無いものは画面でリンクにならないので、行き先に数えない。
	readmePairMDLink  = regexp.MustCompile(`\]` + readmePairTarget)
	readmePairBracket = regexp.MustCompile(`\[([^\[\]]*)\](?:` + readmePairTarget + `)?`)
	readmePairRefDef  = regexp.MustCompile(`^ {0,3}\[([^\[\]]+)\]:\s*<?([^\s>]+)>?.*$`)
	readmePairRefUse  = regexp.MustCompile("`[^`]+`|\\[([^\\[\\]]*)\\](\\[[^\\[\\]]*\\]|\\(|)")
	readmePairRule    = regexp.MustCompile(`^\|?\s*:?-+:?\s*(?:\|\s*:?-+:?\s*)*\|?$`)
	readmePairBlock   = regexp.MustCompile(`^\s*(?:[-*+]\s|\d+[.)]\s|[>#<])`)
	readmePairAttr    = regexp.MustCompile(`(src|srcset|href)="([^"]*)"`)
	readmePairSetext  = regexp.MustCompile(`^[\s>]*(?:=+|-+)\s*$`)
	readmePairTilde   = regexp.MustCompile(`^[\s>]*(?:(?:[-*+]|\d+[.)])\s+)*~~~`)
	readmePairBare    = regexp.MustCompile(`https?://[^\s)<>"]+`)
	readmePairAlt     = regexp.MustCompile(`<[^>]*?\salt="([^"]*)"[^>]*>`)
	readmePairTag     = regexp.MustCompile(`</?[a-zA-Z][^>]*>`)
	readmePairNumber  = regexp.MustCompile(`\d+(?:\.\d+)*|[①-⑳]`)
	readmePairBadge   = regexp.MustCompile(`img\.shields\.io/badge/[^-/]+-(\d+\.\d+\.\d+)-`)
	readmePairItem    = regexp.MustCompile(`^\s*(?:[-*+]|\d+\.)\s`)
	readmePairVaries  = regexp.MustCompile(`<[^<>]*>|"[^"]*"|'[^']*'`)
	readmePairLabels  = regexp.MustCompile(`"[^"]*"|\|[^|]*\|`)
	readmePairIndent  = regexp.MustCompile(`^(?: {4}| {0,3}\t)`)
	readmePairAllowed = strings.NewReplacer("日本語", "", "進捗", "", "あなたの対応待ち", "", "追加で指定する", "", "マージと完了", "")
	readmePairEscape  = regexp.MustCompile(`\\[\[\]()<]`)
	readmePairURLAttr = regexp.MustCompile(`(?i)(?:^|\s)(?:src|srcset|href)\s*=\s*.?`)
	readmePairQuoted  = regexp.MustCompile(`^\s?(?:src|srcset|href)="$`)
)

// WHY: 参照形式は定義が別の節にあるので、行き先を使う所へ先に移さないと節ごとに比べられない。
func readmePairInline(text string) string {
	lines := strings.Split(text, "\n")
	defs, fenced := map[string]string{}, false
	label := func(v string) string { return strings.ToLower(strings.Join(strings.Fields(v), " ")) }
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
		} else if m := readmePairRefDef.FindStringSubmatch(line); m != nil && !fenced {
			defs[label(m[1])], lines[i] = m[2], ""
		}
	}
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
		} else if !fenced {
			lines[i] = readmePairRefUse.ReplaceAllStringFunc(line, func(found string) string {
				m := readmePairRefUse.FindStringSubmatch(found)
				if strings.HasPrefix(found, "`") || m[2] == "(" {
					return found
				}
				ref := strings.Trim(m[2], "[]")
				if ref == "" {
					ref = m[1]
				}
				if to, ok := defs[label(ref)]; ok {
					return "[" + m[1] + "](" + to + ")"
				}
				return found
			})
		}
	}
	return strings.Join(lines, "\n")
}

func readmePairSections(text string) []readmePairSection {
	out := []readmePairSection{{title: "冒頭"}}
	var open *readmePairFence
	for _, line := range strings.Split(text, "\n") {
		cur := &out[len(out)-1]
		mark, isMark := strings.CutPrefix(strings.TrimSpace(line), "```")
		switch {
		case isMark && open == nil:
			open = &readmePairFence{lang: mark}
		case isMark:
			// WHY: 抜いた囲みの後の行が前の表の行に数えられないように、空行を残す。
			cur.fences, cur.prose, open = append(cur.fences, *open), append(cur.prose, ""), nil
		case open != nil:
			open.lines = append(open.lines, line)
		case readmePairHeading.MatchString(line):
			m := readmePairHeading.FindStringSubmatch(line)
			out = append(out, readmePairSection{level: len(m[1]), title: m[2], prose: []string{m[2]}})
		default:
			cur.prose = append(cur.prose, line)
		}
	}
	return out
}

func readmePairFences(s readmePairSection) []string {
	out := make([]string, 0, len(s.fences))
	for _, f := range s.fences {
		body := strings.Join(f.lines, "\n")
		switch f.lang {
		case "bash", "sh":
			body = readmePairVaries.ReplaceAllString(body, "…")
		case "mermaid":
			body = readmePairLabels.ReplaceAllString(body, "…")
		case "text":
			body = fmt.Sprintf("%d行", len(f.lines))
		}
		out = append(out, f.lang+": "+body)
	}
	return out
}

// WHY: 表の行は行頭の縦線が無くても続くので、区切りの行から空行か次の塊までを数える。
func readmePairTables(s readmePairSection) []string {
	var out []string
	var cols []int
	prev := ""
	cells := func(row string) int {
		row = strings.ReplaceAll(row, `\|`, "")
		return strings.Count(strings.TrimSuffix(strings.TrimPrefix(row, "|"), "|"), "|") + 1
	}
	for _, line := range append(slices.Clone(s.prose), "") {
		row := strings.TrimSpace(line)
		switch {
		case cols != nil && (strings.HasPrefix(row, "|") || row != "" && !readmePairBlock.MatchString(line)):
			cols = append(cols, cells(row))
		case cols != nil:
			out = append(out, fmt.Sprintf("%d行 列数%v", len(cols), cols))
			cols = nil
		case prev != "" && strings.Contains(row, "|") && readmePairRule.MatchString(row):
			cols = []int{cells(prev), cells(row)}
		}
		prev = row
	}
	return out
}

func readmePairItems(s readmePairSection) []string {
	n := 0
	for _, line := range s.prose {
		if readmePairItem.MatchString(line) {
			n++
		}
	}
	return []string{strconv.Itoa(n)}
}

func readmePairCodes(s readmePairSection) []string {
	found := readmePairCode.FindAllString(strings.Join(s.prose, "\n"), -1)
	out := make([]string, 0, len(found))
	for _, c := range found {
		out = append(out, readmePairVaries.ReplaceAllString(c, "…"))
	}
	slices.Sort(out)
	return out
}

// WHY: 入れ子のリンクを取りこぼさないように、内側の角括弧から順にほどく。
func readmePairLinked(text string) (found []string, rest string) {
	rest = readmePairCode.ReplaceAllString(text, "")
	for readmePairBracket.MatchString(rest) {
		for _, m := range readmePairBracket.FindAllStringSubmatchIndex(rest, -1) {
			if m[4] < 0 {
				continue
			}
			// WHY: 画像は押しても開けないので、行き先に ! を付けてリンクと取り違えないようにする。
			mark := ""
			if strings.HasSuffix(rest[:m[0]], "!") {
				mark = "!"
			}
			found = append(found, mark+rest[m[4]:m[5]])
		}
		rest = readmePairBracket.ReplaceAllString(rest, "$1")
	}
	for _, m := range readmePairAttr.FindAllStringSubmatch(rest, -1) {
		mark := "!"
		if m[1] == "href" {
			mark = ""
		}
		found = append(found, mark+m[2])
	}
	return found, readmePairAttr.ReplaceAllString(rest, "")
}

func readmePairDestinations(text string) []string {
	found, rest := readmePairLinked(text)
	return append(found, readmePairBare.FindAllString(rest, -1)...)
}

func readmePairLinks(s readmePairSection, p readmePair, self, use string) []string {
	var out []string
	for _, d := range readmePairDestinations(strings.Join(s.prose, "\n")) {
		to := strings.TrimPrefix(d, "!")
		if d == self || strings.HasPrefix(to, "#") || strings.HasPrefix(to, "https://img.shields.io/") || slices.Contains(p.jaOnly, to) {
			continue
		}
		if d == use {
			d = "使い方"
		}
		out = append(out, d)
	}
	slices.Sort(out)
	return out
}

func readmePairNumbers(s readmePairSection) []string {
	text := readmePairCode.ReplaceAllString(strings.Join(s.prose, "\n"), "")
	text = readmePairMDLink.ReplaceAllString(text, "]")
	text = readmePairAlt.ReplaceAllString(text, " $1 ")
	text = readmePairBare.ReplaceAllString(readmePairTag.ReplaceAllString(text, ""), "")
	var out []string
	for _, n := range readmePairNumber.FindAllString(text, -1) {
		if v, err := strconv.Atoi(n); err != nil || v >= 2 {
			out = append(out, n)
		}
	}
	return out
}

func readmePairSlug(title string) string {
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

func readmePairAnchors(s readmePairSection, all []readmePairSection) []string {
	var out []string
	for _, d := range readmePairDestinations(strings.Join(s.prose, "\n")) {
		anchor, ok := strings.CutPrefix(d, "#")
		if !ok {
			continue
		}
		at := slices.IndexFunc(all[1:], func(h readmePairSection) bool { return readmePairSlug(h.title) == anchor })
		if at < 0 {
			out = append(out, "無い見出し "+d)
			continue
		}
		out = append(out, fmt.Sprintf("%d番目の見出し", at+1))
	}
	slices.Sort(out)
	return out
}

func readmePairOutline(all []readmePairSection) []string {
	out := make([]string, 0, len(all)-1)
	for _, s := range all[1:] {
		out = append(out, strings.Repeat("#", s.level)+" "+s.title)
	}
	return out
}

// WHY: 本文に混ざる書き方・閉じていない囲み・画面に出ないコメントは比べ損ねるので、書き方ごと止める。
func readmePairUnread(path, text string) []string {
	var out []string
	prev, fenced, opened, depth := "", false, 0, ""
	for i, line := range strings.Split(text, "\n") {
		mark, isFence := strings.CutPrefix(strings.TrimSpace(line), "```")
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		bare := readmePairCode.ReplaceAllString(line, "")
		otherAttr := slices.ContainsFunc(readmePairURLAttr.FindAllString(bare, -1), func(v string) bool { return !readmePairQuoted.MatchString(v) })
		switch {
		// WHY: 閉じる行に字が続くか深さがずれると画面では囲みが閉じず、後ろの節がコードになる。
		case isFence && fenced && (mark != "" || indent != depth):
			out = append(out, fmt.Sprintf("%s:%d: 囲みの閉じる行は、開く行と同じ字下げの ``` だけにする", path, i+1))
			fenced = false
		case isFence && !fenced && strings.HasPrefix(mark, "`"):
			out = append(out, fmt.Sprintf("%s:%d: 囲みは ``` の3つで開く", path, i+1))
			fenced, opened, depth = true, i+1, indent
		case isFence:
			fenced, opened, depth = !fenced, i+1, indent
		case fenced:
		// WHY: 打ち消した括弧は画面でリンクにならないのに、行き先に数えてしまう。
		case readmePairEscape.MatchString(bare):
			out = append(out, fmt.Sprintf("%s:%d: 括弧の前にバックスラッシュを置かない。字として見せるなら ` で囲む", path, i+1))
		// WHY: 行き先を拾えない書き方の属性があると、片方の版だけのリンクが比べから漏れる。
		case otherAttr:
			out = append(out, fmt.Sprintf("%s:%d: HTML の属性は href=\"…\" の形で、小文字と二重引用符で書く", path, i+1))
		case strings.Contains(bare, "<!--"):
			out = append(out, fmt.Sprintf("%s:%d: HTML のコメントは使わない。要らない文は消す", path, i+1))
		case readmePairTilde.MatchString(line):
			out = append(out, fmt.Sprintf("%s:%d: ~~~ の囲みは使わない。``` で囲む", path, i+1))
		case strings.TrimSpace(prev) == "" && readmePairIndent.MatchString(line):
			out = append(out, fmt.Sprintf("%s:%d: 字下げの囲みは使わない。``` で囲む", path, i+1))
		case readmePairSetext.MatchString(line) && strings.Trim(prev, " \t\r>") != "":
			out = append(out, fmt.Sprintf("%s:%d: 下線の見出しは使わない。# の見出しにし、区切り線なら前に空行を置く", path, i+1))
		}
		prev = line
	}
	if fenced {
		out = append(out, fmt.Sprintf("%s:%d: 閉じていない ``` の囲みがある。``` で閉じる", path, opened))
	}
	return out
}

//declscope:shared
func readmePairCompare(p readmePair, en, ja, version string) []string {
	var out []string
	fail := func(file, section, what string, a, b any) {
		out = append(out, fmt.Sprintf("%s: 節「%s」の%s が違う: 英語 %q / 日本語 %q", file, section, what, a, b))
	}
	for _, v := range []struct{ path, text, to string }{{p.enPath, en, p.toJa}, {p.jaPath, ja, p.toEn}} {
		out = append(out, readmePairUnread(v.path, v.text)...)
		// WHY: 裸の URL は閉じ忘れたリンクの残りも拾うので、版の行き来には数えない。
		if linked, _ := readmePairLinked(readmePairInline(v.text)); !slices.Contains(linked, v.to) {
			out = append(out, v.path+": もう一方の版へのリンクが無い: "+v.to)
		}
		if m := readmePairBadge.FindStringSubmatch(v.text); p.badge && (m == nil || m[1] != version) {
			out = append(out, fmt.Sprintf("%s: 版のバッジが plugin.json の %s と違う: %q", v.path, version, m))
		}
	}
	for i, line := range strings.Split(en, "\n") {
		line = readmePairBare.ReplaceAllString(readmePairAttr.ReplaceAllString(readmePairMDLink.ReplaceAllString(line, "]$2"), ""), "")
		if strings.IndexFunc(readmePairAllowed.Replace(line), func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Han) }) >= 0 {
			out = append(out, fmt.Sprintf("%s:%d: 英語の版に日本語が残っている: %s", p.enPath, i+1, line))
		}
	}
	a := readmePairSections(readmePairInline(strings.Replace(en, p.enOnly, "", 1)))
	b := readmePairSections(readmePairInline(ja))
	depth := func(x, y readmePairSection) bool { return x.level == y.level }
	if !slices.EqualFunc(a, b, depth) {
		at := 0
		for at < min(len(a), len(b))-1 && depth(a[at], b[at]) {
			at++
		}
		fail(p.enPath+" と "+p.jaPath, a[at].title, "あたりから、見出しの数か深さ", readmePairOutline(a), readmePairOutline(b))
		return out
	}
	for i := range a {
		for _, c := range []struct {
			what   string
			en, ja []string
		}{
			{"コマンド・図・囲み", readmePairFences(a[i]), readmePairFences(b[i])},
			{"表", readmePairTables(a[i]), readmePairTables(b[i])},
			{"箇条の数", readmePairItems(a[i]), readmePairItems(b[i])},
			{"コードの字", readmePairCodes(a[i]), readmePairCodes(b[i])},
			{"リンクの行き先", readmePairLinks(a[i], p, p.toJa, p.enUse), readmePairLinks(b[i], p, p.toEn, p.jaUse)},
			{"ページの中のリンク", readmePairAnchors(a[i], a), readmePairAnchors(b[i], b)},
			{"数", readmePairNumbers(a[i]), readmePairNumbers(b[i])},
		} {
			broken := slices.ContainsFunc(append(slices.Clone(c.en), c.ja...), func(v string) bool { return strings.HasPrefix(v, "無い見出し") })
			if broken || !slices.Equal(c.en, c.ja) {
				fail(p.enPath+" と "+p.jaPath, a[i].title+" / "+b[i].title, c.what, c.en, c.ja)
			}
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

func TestReadmeVersionsStayInStep(t *testing.T) {
	var plugin struct{ Version string }
	if err := json.Unmarshal([]byte(readmePairRead(t, ".claude-plugin/plugin.json")), &plugin); err != nil {
		t.Fatal(err)
	}
	for _, p := range readmePairs {
		for _, msg := range readmePairCompare(p, readmePairRead(t, p.enPath), readmePairRead(t, p.jaPath), plugin.Version) {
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
	if got := readmePairCompare(pair, en, ja, "1.2.3"); len(got) != 0 {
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
		got := strings.Join(readmePairCompare(pair, strings.Replace(en, c.old, c.new, 1), ja, "1.2.3"), "\n")
		if !strings.Contains(got, c.want) {
			t.Errorf("%s は %q を出して落ちる: %q", name, c.want, got)
		}
	}
}
