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
	"internal/engine/interface/stepcli/",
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
	"internal/engine/application/reply/",
	"internal/engine/application/brief/",
	"internal/engine/application/engine/read.go",
	"internal/engine/application/wrap/run.go",
	"internal/engine/domain/step/facts.go",
	"internal/engine/infrastructure/templates/",
	"internal/engine/infrastructure/worktree/",
	"cmd/loopctl/hook.go",
	"internal/platform/",
	"internal/record/",
	"cmd/loopctl/main.go",
	"internal/board/",
	"internal/distribution/",
	"internal/engine/application/wrap/precheck.go",
	"internal/engine/application/wrap/space.go",
	"internal/engine/application/wrap/whole.go",
	"internal/engine/application/wrap/room.go",
	"internal/engine/infrastructure/check/room.go",
	"internal/engine/infrastructure/check/whole.go",
	"internal/engine/infrastructure/check/failures.go",
	"internal/engine/domain/step/judge.go",
	"internal/engine/domain/step/reason.go",
	"internal/i18n/",
}

// WHY: 決まりのファイルの節は読むフックとエージェントが日本語の字で探し、言語の名はどちらの文でもその言語で書く
var bilingualFixed = map[string][]string{
	// WHY: 理由の文の末尾から日本語の句点を落とすための字で、人に出す文ではない
	"internal/runner/application/runner.go": {"。"},

	// WHY: すぐ消す一時のファイルに書くだけの字で、人に出る文には入らない
	"internal/runner/infrastructure/preflight/preflight.go": {"事前点検の空打ち"},

	// WHY: YAML のキーは設定の字で引き、2つの文は実行の依頼文に入るので、言葉を替えると依頼文が変わる
	"internal/engine/infrastructure/settings/project.go": {"軸", "問い", "観点", "分野", "見るもの", "名前", "取り方", "載せてよいもの",
		"%s（見るもの: %s。取り方: %s。載せてよいもの: %s）", "直近 %d 本の PR のうち %d 本まで。%d 本未満なら、その周のテーマの1つをリファクタリングにする"},

	// WHY: 性質の試験が日本語の字で見分けるので、定数は日本語のまま持ち、英語のループには別の定数を書く
	"internal/record/domain/limit.go": {"テーマ全体の上限（テーマのレーンと下のレーンの合計の試行・実行中の時間・トークン）に当たった。「もう一度」で合計を0に戻すか、「やめる」で閉じる"},

	// WHY: 依頼文だけに入る字。依頼文は、どちらの言語のループでも日本語で書く
	"internal/engine/application/brief/brief.go":        {"英語", "日本語", "平易な英語の短い文", "です・ます調の短い文", "（", "）"},
	"internal/engine/application/reply/sketch.go":       {"文字列（%d字まで）", "整数", "true か false"},
	"internal/engine/application/reply/shape_design.go": {"。リポジトリの根からの相対。末尾が / ならその下の全部"},
	"internal/engine/application/reply/shape_accept.go": {"。met なら、その条件の証拠のファイル1つの場所だけ（作業の場所の根からの相対か絶対）。説明・複数の場所・* は断られる",
		"。全部の条件が met なら必須。PR の本文を書いたファイルの場所（「PR の本文を書く場所」のとおり）"},
	"internal/engine/application/reply/shape_intake.go": {"。採る要求で必須。何をする PR かが分かる英語（例 tell-user-save-failed）",
		"。採る要求で必須。誰が・どの場面で・何に困り、どうなればよいか。根拠の場所"},
	"internal/engine/application/reply/shape_formal.go": {"。手順0の表のどの行に当たるかと、その訳", "。調べる対象。checked と skipped で要る",
		"。置いた前提と大きさ。checked で要る", "。起きる順番。open は問いの premise に収まる長さ", "。仕様に書かなかった動き",
		// WHY: 画面に出す文でなく、返答の中の証明されたという言い方を日英の両方で探す型
		`(?i)証明($|[^書])|正しいと保証|正しさを保証|\bprov(e|ed|en|es)\b|\bproofs?\b`},

	// WHY: 日本語の問いだけが通る道の字と、日本語のかっこも読む型。英語の問いの断りには出ない
	"internal/engine/application/reply/plain.go":    {"記号", `(^|[\s（(「])/[A-Za-z0-9_.-]+|[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+`, `([{<"'*“‘（「『`},
	"internal/engine/application/reply/question.go": {"作りを見直す"},

	// WHY: 控えのコミットの中だけに残る字で、記録にも画面にも出ない
	"internal/engine/infrastructure/worktree/git.go": {"前の試行の残り"},

	"internal/distribution/infrastructure/loopfolder/draft.go": {"## プロジェクトの例外", "なし"},
	"internal/distribution/interface/distributioncli/init.go":  {"日本語"},

	// WHY: 画面に出す文でなく、日本語のかっこの中の記号を探す型
	"internal/board/domain/wording/clean.go": {`（[^（）()]*）|\([^（）()]*\)`},

	// WHY: 画面に出す文でなく、git と gh の字を読む型と、gh へ送る見出しと問い合わせの字
	"internal/board/application/boardview/conflict.go":     {`^Merge pull request #([0-9]+) from`},
	"internal/board/infrastructure/pullwrite/pullwrite.go": {"Something went wrong", "is not mergeable", "Accept: application/vnd.github.diff"},
	"internal/board/infrastructure/source/pulls.go": {
		"number url state isDraft mergeable headRefOid baseRefName isMergeQueueEnabled changedFiles createdAt mergedAt closedAt",
		"baseRef{target{oid ... on Commit{committedDate}}}",
		"title body additions deletions",
		"... on CheckRun{name status conclusion} ... on StatusContext{context state}}}}}}}",
		"}} fragment f on PullRequest{",
	},

	// WHY: 仕事の名と戻る理由はコードが比べる字で、引用の理由は変異の表が字で探す
	"internal/engine/domain/step/judge.go": {"候補の洗い出し", "市場の調べ", "成長施策の要求票", "PR の前の検査が落ちた", "CI が落ちた", "引用のずれた前提がある"},
	// WHY: 記録の行をこの頭の字で読み分ける
	"internal/engine/application/wrap/precheck.go": {"PR の前の検査が落ちた:"},

	// WHY: 検査の道具が出す日本語の字を読み分ける型で、人に出す文は英語を別に組む
	"internal/engine/infrastructure/check/failures.go": {"## 落ちた検査", "流していない:", `^(.+?)（(.+) の成果が無い）$`, `^(.+?)（(.+) の依存が入っていない）$`},
}

var (
	bilingualJapanese    = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。「」（）・]`)
	bilingualPlaceholder = regexp.MustCompile(`%(?:\[([1-9]\d*)\])?([a-zA-Z])`)
	bilingualWord        = regexp.MustCompile(`[A-Za-z]{2}`)
	bilingualProse       = regexp.MustCompile(`(?:^|[\s(])[A-Za-z][a-z'’]+[,:]?\s+(?:%\S+\s+)?[A-Za-z]{2}|[a-z]{2}: $`)
	bilingualSinks       = []string{"errors.New", "fmt.Errorf", "fmt.Print", "fmt.Printf", "fmt.Println",
		"fmt.Fprint", "fmt.Fprintf", "fmt.Fprintln", "http.Error"}
)

// WHY: 英語だけの文は日本語の字の検査に当たらないので、Board では書く口の字と文の形の英語も落とす
const bilingualEnglishPlace = "internal/board/"

func bilingualEnglish(text string) bool {
	return bilingualWord.MatchString(bilingualPlaceholder.ReplaceAllString(text, ""))
}

func bilingualSinkProblem(call *ast.CallExpr) (string, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	if id, ok := sel.X.(*ast.Ident); !ok || !slices.Contains(bilingualSinks, id.Name+"."+sel.Sel.Name) {
		return "", false
	}
	for _, arg := range call.Args {
		if text, ok := bilingualText(arg); ok && bilingualEnglish(text) && !bilingualProse.MatchString(text) && !bilingualJapanese.MatchString(text) {
			return text, true
		}
	}
	return "", false
}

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
	checksEnglish := strings.HasPrefix(s.dir+"/", bilingualEnglishPlace)
	inPair := map[ast.Node]bool{}
	var out []Violation
	ast.Inspect(s.file, func(n ast.Node) bool {
		if inPair[n] {
			return false
		}
		switch x := n.(type) {
		case *ast.ImportSpec:
			return false
		case *ast.Field:
			return false
		case *ast.CallExpr:
			if text, found := bilingualSinkProblem(x); checksEnglish && found {
				out = append(out, s.at(x.Pos(), "英語だけの文 %q がある。message.New か message.Errorf で、日本語と英語の組にする", text))
			}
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
			if !ok || slices.Contains(bilingualFixed[s.rel], strings.TrimSpace(text)) {
				return true
			}
			only := ""
			switch {
			case speaksBoth && bilingualJapanese.MatchString(text):
				only = "日本語"
			case checksEnglish && bilingualProse.MatchString(text):
				only = "英語"
			default:
				return true
			}
			out = append(out, s.at(x.Pos(), "%sだけの文 %q がある。message.New か message.Errorf で、日本語と英語の組にする", only, text))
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

func TestEnglishOnlySentencesOnTheBoardAreFound(t *testing.T) {
	for _, c := range []struct{ code, want string }{
		{`message.New("要求", "Cannot read the board")`, ""},
		{`message.Errorf("読めない: %w", "Cannot read: %w", err)`, ""},
		{`fmt.Errorf("%w: %s", err, name)`, ""},
		{`errors.New(last)`, ""},
		{`"application/json"`, ""},
		{`errors.New("Cannot read the board")`, "英語だけの文"},
		{`errors.New("Unreadable")`, "英語だけの文"},
		{`fmt.Fprintln(w, "Unreadable")`, "英語だけの文"},
		{`w.Say("failed: "+a)`, "英語だけの文"},
	} {
		found := bilingualFound(t, "internal/board/x.go", c.code)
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
			if found := bilingualFound(t, "internal/board/x.go", code); len(found) != 1 {
				t.Errorf("ほかのファイルの %s を通す: %v", code, found)
			}
		}
	}
}
