package archrule

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const bilingualPackage = "github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"

var bilingualPlaces = []string{
	"internal/runner/",
	"cmd/loopctl/runner.go",
	"internal/engine/interface/enginecli/",
	"internal/engine/application/engine/turn.go",
	"internal/engine/application/engine/figures.go",
	"internal/engine/infrastructure/settings/",
	"internal/engine/infrastructure/agentsettings/",
	"internal/engine/infrastructure/guard/",
	"internal/engine/infrastructure/orderfile/",
	"internal/engine/infrastructure/outcomefile/",
	"internal/engine/infrastructure/stepfile/",
	"internal/engine/infrastructure/signal/",
	"internal/engine/application/guards/",
	"internal/engine/domain/guardsettings/",
	"cmd/loopctl/hook.go",
	"internal/platform/",
	"internal/record/",
	"cmd/loopctl/main.go",
	"internal/distribution/",
	"internal/i18n/",
}

// WHY: 決まりのファイルの節は読むフックとエージェントが日本語の字で探し、言語の名はどちらの文でもその言語で書く
var bilingualFixed = map[string][]string{
	// WHY: 理由の文の末尾から日本語の句点を落とすための字で、人に出す文ではない
	"internal/runner/application/runner.go": {"。"},

	// WHY: 点検の空打ちが書く字とコミットの文は、フックに判定させる入力なので、言語で変えると判定が変わる
	"internal/runner/infrastructure/preflight/preflight.go": {"事前点検の空打ち\n", "事前点検の空打ち"},

	// WHY: YAML のキーは設定の字で引き、2つの文は実行の依頼文に入るので、言葉を替えると依頼文が変わる
	"internal/engine/infrastructure/settings/project.go": {"軸", "問い", "観点", "分野", "見るもの", "名前", "取り方", "載せてよいもの",
		"%s（見るもの: %s。取り方: %s。載せてよいもの: %s）", "直近 %d 本の PR のうち %d 本まで。%d 本未満なら、その周のテーマの1つをリファクタリングにする"},

	// WHY: 性質の試験が日本語の字で見分けるので、定数は日本語のまま持ち、英語のループには別の定数を書く
	"internal/record/domain/limit.go": {"テーマ全体の上限（テーマのレーンと下のレーンの合計の試行・実行中の時間・トークン）に当たった。「もう一度」で合計を0に戻すか、「やめる」で閉じる"},

	"internal/distribution/infrastructure/loopfolder/draft.go": {"## プロジェクトの例外", "なし"},
	"internal/distribution/interface/distributioncli/init.go":  {"日本語"},
}

var (
	bilingualJapanese    = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。「」（）・]`)
	bilingualPlaceholder = regexp.MustCompile(`%(?:\[([1-9]\d*)\])?([a-zA-Z])`)
)

func bilingualText(e ast.Expr) (string, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		text, err := strconv.Unquote(x.Value)
		return text, x.Kind == token.STRING && err == nil
	case *ast.BinaryExpr:
		left, ok := bilingualText(x.X)
		right, also := bilingualText(x.Y)
		return left + right, ok && also && x.Op == token.ADD
	}
	return "", false
}

func bilingualPlaceholders(format string) (slots []string, values []int, closed bool) {
	rest, next := strings.ReplaceAll(format, "%%", ""), 1
	matches := bilingualPlaceholder.FindAllStringSubmatch(rest, -1)
	slots, values = make([]string, 0, len(matches)), make([]int, 0, len(matches))
	for _, m := range matches {
		if n, err := strconv.Atoi(m[1]); err == nil {
			next = n
		}
		slots, values = append(slots, fmt.Sprintf("%d%s", next, m[2])), append(values, next)
		next++
	}
	slices.Sort(slots)
	slices.Sort(values)
	return slices.Compact(slots), slices.Compact(values), !strings.Contains(bilingualPlaceholder.ReplaceAllString(rest, ""), "%")
}

func bilingualPairProblem(call *ast.CallExpr) string {
	if len(call.Args) < 2 {
		return "日本語と英語の2つの文を渡す"
	}
	ja, ok := bilingualText(call.Args[0])
	en, also := bilingualText(call.Args[1])
	inJapanese, values, closed := bilingualPlaceholders(ja)
	inEnglish, _, alsoClosed := bilingualPlaceholders(en)
	given := len(call.Args) - 2
	switch {
	case call.Ellipsis.IsValid():
		return "値は ... でまとめず、1つずつ渡す"
	case !ok || !also:
		return "2つの文は字の定数で書く（変わる所は %s で埋める）"
	case (ja == "") != (en == ""):
		return "片方の文が空"
	case bilingualJapanese.MatchString(en):
		return "英語の文に日本語が混じる"
	case !closed || !alsoClosed:
		return "埋める所は %s か %[1]s の形だけで書く（% そのものは %% と書く）"
	case !slices.Equal(inJapanese, inEnglish):
		return fmt.Sprintf("埋める所が2つの文で違う（日本語 %v・英語 %v）", inJapanese, inEnglish)
	case len(values) != given || (given > 0 && values[given-1] != given):
		return fmt.Sprintf("文が使う値は %v 番目で、渡す値は %d 個", values, given)
	}
	return ""
}

func bilingualPackageName(file *ast.File) string {
	for _, spec := range file.Imports {
		if p, err := strconv.Unquote(spec.Path.Value); err != nil || p != bilingualPackage {
			continue
		}
		if spec.Name != nil {
			return spec.Name.Name
		}
		return path.Base(bilingualPackage)
	}
	return ""
}

func bilingualProblems(s checkedFile) []Violation {
	name := bilingualPackageName(s.file)
	speaksBoth := slices.ContainsFunc(bilingualPlaces, func(place string) bool {
		return s.rel == place || strings.HasPrefix(s.dir+"/", place)
	})
	inPair := map[ast.Node]bool{}
	var out []Violation
	ast.Inspect(s.file, func(n ast.Node) bool {
		if inPair[n] {
			return false
		}
		switch x := n.(type) {
		case *ast.CallExpr:
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "New" && sel.Sel.Name != "Errorf") {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); !ok || id.Name != name {
				return true
			}
			if problem := bilingualPairProblem(x); problem != "" {
				out = append(out, s.at(x.Pos(), "%s.%s: %s", name, sel.Sel.Name, problem))
			}
			for _, sentence := range x.Args[:min(2, len(x.Args))] {
				inPair[sentence] = true
			}
		case *ast.BasicLit:
			text, ok := bilingualText(x)
			if speaksBoth && ok && bilingualJapanese.MatchString(text) && !slices.Contains(bilingualFixed[s.rel], strings.TrimSpace(text)) {
				out = append(out, s.at(x.Pos(), "日本語だけの文 %q がある。message.New か message.Errorf で、日本語と英語の組にする", text))
			}
		}
		return true
	})
	return out
}

func TestEveryMessageForPeopleIsWrittenInBothLanguages(t *testing.T) {
	files, err := checkedFiles(moduleRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range files {
		for _, v := range bilingualProblems(s) {
			t.Error(v)
		}
	}
	for _, place := range bilingualPlaces {
		if !slices.ContainsFunc(files, func(s checkedFile) bool { return s.rel == place || strings.HasPrefix(s.dir+"/", place) }) {
			t.Errorf("2つの言葉で話す所 %s に、Go のファイルが無い", place)
		}
	}
}

func TestBrokenPairsAndJapaneseOnlySentencesAreFound(t *testing.T) {
	for _, c := range []struct{ code, want string }{
		{`message.New("要求", "requests")`, ""},
		{`message.New("%s（%d件）", "%[2]d in %[1]s", a, b)`, ""},
		{`message.New("%d%%・"+"%[1]d", "%d%%", a)`, ""},
		{`message.New("%[1]s（%[1]q）", "%[1]q (%[1]s)", a)`, ""},
		{`message.New("", "")`, ""},
		{`message.Errorf("読めない: %w", "Cannot read: %w", err)`, ""},
		{`message.New("%s", "%s", message.New("要求", "requests"))`, ""},
		{`message.New("a", "a"), "Cannot read"`, ""},
		{`message.Errorf("読めない: %v", "Cannot read: %v", args...)`, "1つずつ渡す"},
		{`message.New("%[0]s", "%[0]s", a)`, "の形だけで書く"},
		{`message.New("%[01]s", "%[01]s", a)`, "の形だけで書く"},
		{`message.New("%[1]2s", "%[1]2s", a)`, "の形だけで書く"},
		{`message.New("%5d", "%5d", a)`, "の形だけで書く"},
		{`message.New("%.1f", "%.1f", a)`, "の形だけで書く"},
		{`message.New("%[2]s", "%[2]s", a)`, "渡す値は 1 個"},
		{`message.New("%[2]s", "%[2]s", a, b)`, "渡す値は 2 個"},
		{`message.New(ja, "x")`, "字の定数で書く"},
		{`message.New("x"+ja, "x")`, "字の定数で書く"},
		{`message.New("要求")`, "2つの文を渡す"},
		{`message.New("要求", "")`, "片方の文が空"},
		{`message.New("要求", "requests（要求）")`, "日本語が混じる"},
		{`message.New("100%", "100%")`, "%% と書く"},
		{`message.New("%s", "%d", a)`, "2つの文で違う"},
		{`message.New("%s と %s", "%[1]s", a, b)`, "2つの文で違う"},
		{`message.Errorf("読めない: %w", "Cannot read: %v", err)`, "2つの文で違う"},
		{`message.New("%s", "%s")`, "渡す値は 0 個"},
		{`message.New("要求", "requests", a)`, "渡す値は 1 個"},
		{`message.New("%s", "%s", message.New("要求", "%d"))`, "2つの文で違う"},
		{`other.New("x", message.New("要求", "%d"))`, "2つの文で違う"},
		{`message.New("%s", "%s", "要求")`, "日本語だけの文"},
		{`errors.New("読めない")`, "日本語だけの文"},
		{`fmt.Fprintln(w, "読めない: "+a)`, "日本語だけの文"},
		{`message.New("要求", "requests").In(l) + "を置いた"`, "日本語だけの文"},
	} {
		found := bilingualFound(t, "internal/distribution/x.go", c.code)
		if (len(found) == 0) != (c.want == "") || (len(found) > 0 && !strings.Contains(found[0].Message, c.want)) {
			t.Errorf("%s: %v（期待 %q）", c.code, found, c.want)
		}
	}
}

func bilingualFound(t *testing.T, rel, code string) []Violation {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "x.go", "package x\n\nimport \""+bilingualPackage+"\"\n\nvar _ = []any{"+code+"}\n", 0)
	if err != nil {
		t.Fatal(err)
	}
	return bilingualProblems(checkedFile{rel: rel, dir: path.Dir(rel), file: file, fset: fset})
}

func TestTheWordsLeftInJapaneseAreAllowedOnlyWhereTheyAreNeeded(t *testing.T) {
	for rel, words := range bilingualFixed {
		for _, word := range words {
			code := strconv.Quote("\n" + word + "\n")
			if found := bilingualFound(t, rel, code); len(found) != 0 {
				t.Errorf("%s で要る語を断る: %v", rel, found)
			}
			if found := bilingualFound(t, "internal/distribution/x.go", code); len(found) != 1 {
				t.Errorf("ほかのファイルの %s を通す: %v", code, found)
			}
		}
	}
}
