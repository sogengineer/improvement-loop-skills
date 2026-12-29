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

var bilingualPlaces = []string{"cmd/loopctl/main.go", "internal/distribution/", "internal/i18n/"}

// WHY: 決まりのファイルの節は読むフックとエージェントが日本語の字で探し、言語の名はどちらの文でもその言語で書く
var bilingualFixed = []string{"## プロジェクトの例外", "なし", "日本語"}

var (
	bilingualJapanese    = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。「」（）・]`)
	bilingualPlaceholder = regexp.MustCompile(`%[-+#0]*(?:\[(\d+)\])?[0-9.]*([a-zA-Z])`)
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

func bilingualPlaceholders(format string) ([]string, bool) {
	rest, next := strings.ReplaceAll(format, "%%", ""), 1
	matches := bilingualPlaceholder.FindAllStringSubmatch(rest, -1)
	found := make([]string, 0, len(matches))
	for _, m := range matches {
		if n, err := strconv.Atoi(m[1]); err == nil {
			next = n
		}
		found = append(found, fmt.Sprintf("%d%s", next, m[2]))
		next++
	}
	slices.Sort(found)
	return slices.Compact(found), !strings.Contains(bilingualPlaceholder.ReplaceAllString(rest, ""), "%")
}

func bilingualPairProblem(call *ast.CallExpr) string {
	if len(call.Args) < 2 {
		return "日本語と英語の2つの文を渡す"
	}
	ja, ok := bilingualText(call.Args[0])
	en, also := bilingualText(call.Args[1])
	inJapanese, closed := bilingualPlaceholders(ja)
	inEnglish, alsoClosed := bilingualPlaceholders(en)
	switch {
	case !ok || !also:
		return "2つの文は字の定数で書く（変わる所は %s で埋める）"
	case (ja == "") != (en == ""):
		return "片方の文が空"
	case bilingualJapanese.MatchString(en):
		return "英語の文に日本語が混じる"
	case !closed || !alsoClosed:
		return "% の後ろに種類の字が無い（% そのものは %% と書く）"
	case !slices.Equal(inJapanese, inEnglish):
		return fmt.Sprintf("埋める所が2つの文で違う（日本語 %v・英語 %v）", inJapanese, inEnglish)
	case !call.Ellipsis.IsValid() && len(call.Args)-2 != len(inJapanese):
		return fmt.Sprintf("埋める所は %d か所で、渡す値は %d 個", len(inJapanese), len(call.Args)-2)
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
			if speaksBoth && ok && bilingualJapanese.MatchString(text) && !slices.Contains(bilingualFixed, strings.TrimSpace(text)) {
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
		{`message.New("", "")`, ""},
		{`message.Errorf("読めない: %w", "Cannot read: %w", err)`, ""},
		{`message.New("%s", "%s", a...)`, ""},
		{`message.New("%s", "%s", "日本語")`, ""},
		{`message.New("%s", "%s", message.New("要求", "requests"))`, ""},
		{`message.New("a", "a"), "なし", "\n## プロジェクトの例外\n", "Cannot read"`, ""},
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
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "x.go", "package x\n\nimport \""+bilingualPackage+"\"\n\nvar _ = []any{"+c.code+"}\n", 0)
		if err != nil {
			t.Fatal(err)
		}
		found := bilingualProblems(checkedFile{rel: "internal/distribution/x.go", dir: "internal/distribution", file: file, fset: fset})
		if (len(found) == 0) != (c.want == "") || (len(found) > 0 && !strings.Contains(found[0].Message, c.want)) {
			t.Errorf("%s: %v（期待 %q）", c.code, found, c.want)
		}
	}
}
