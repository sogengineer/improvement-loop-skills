//declscope:core

package wording_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/apps/desktop/application/wording"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardalert"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

var japanese = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。「」（）・]`)

// WHY: 文を名指しで並べると、後から足した片方だけの文を見落とす
func TestEverySentenceInTheFileIsAPair(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "wording.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	read := func(e ast.Expr) string {
		lit, ok := e.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return ""
		}
		text, err := strconv.Unquote(lit.Value)
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	paired, pairs := map[ast.Expr]bool{}, 0
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "New" {
				ja, en := read(x.Args[0]), read(x.Args[1])
				if ja == "" || en == "" || japanese.MatchString(en) {
					t.Errorf("日本語と英語がそろわない: %q %q", ja, en)
				}
				paired[x.Args[0]] = true
				pairs++
			}
		case *ast.BasicLit:
			if japanese.MatchString(read(x)) && !paired[x] {
				t.Errorf("日本語だけの文: %s", x.Value)
			}
		}
		return true
	})
	if pairs == 0 {
		t.Fatal("組の文が1つも無い")
	}
}

func TestSentencesWithValuesInBothLanguages(t *testing.T) {
	for want, got := range map[string]message.Text{
		"merge 1 PR": wording.ConfirmMerge(1), "merge 2 PRs": wording.ConfirmMerge(2),
		"Version 1.2.3": wording.Version("1.2.3"), "Your turn: 2": wording.Turns(2), "1 more": wording.More(1),
		"Awaiting merge: 1":     wording.Ready(1),
		"Your turn: 1":          wording.Counted(boardalert.KindTurn, 1),
		"A loop has stopped: 2": wording.Counted(boardalert.KindStopped, 2),
		"PR is ready: 3":        wording.Counted(boardalert.KindReady, 3),
	} {
		if got.In(message.English) != want || !japanese.MatchString(got.In(message.Japanese)) {
			t.Errorf("%q・%q（期待 %q）", got.In(message.Japanese), got.In(message.English), want)
		}
	}
	for _, kind := range []boardalert.Kind{boardalert.KindTurn, boardalert.KindStopped, boardalert.KindReady} {
		if en := wording.Subject(boardalert.Notice{Kind: kind}, message.English); en == "" || japanese.MatchString(en) {
			t.Errorf("題の無い知らせ: %q", en)
		}
	}
}
