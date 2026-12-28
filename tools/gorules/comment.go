package main

import (
	"fmt"
	"go/build/constraint"
	"regexp"
	"strings"
	"unicode/utf8"
)

const commentWhyMax = 100

var (
	whyComment         = regexp.MustCompile(`^// WHY:(.*)$`)
	trailingWhyComment = regexp.MustCompile(`// WHY:(.*)$`)
	declscopeComment   = regexp.MustCompile(`^//declscope:[a-z]+(?:\(test\))?(?: [a-zA-Z][a-zA-Z0-9,]*)?( // WHY:(.*))?$`)

	// WHY: 良い理由を落とすと書き手が規則を外しに向かうので、迷う形は入れない
	commentLabelHead     = regexp.MustCompile(`^(?:新設|新規|注意|注|補足|備考|メモ|TODO|FIXME|NOTE|HACK|XXX)[:：]`)
	commentBackReference = regexp.MustCompile(`^(?:(?:同上|上の理由|同じ理由|上と同じ)。?$|上と同じ理由(?:で|なので))`)
	commentCopyTail      = regexp.MustCompile(`の写し$`)
	commentNounTail      = regexp.MustCompile(`(?:名|部品|一覧|場所|欄|形|見本)$`)
	commentCauseMarker   = regexp.MustCompile(`ので|ため|と、|[うくぐすつぬぶむるい]と|れば|なら|ても|ない|なく|ず`)
	commentClosingParen  = regexp.MustCompile(`[（(](?:[^（）()]|[（(][^（）()]*[）)])*[）)]$`)

	// WHY: 編集時のフックは別のモジュールで共有できないので、直すときはフックの側と、両方が読む見本も直す
	commentRefSkipped = regexp.MustCompile(strings.Join([]string{
		`https?://[A-Za-z0-9._~:/?#@!$&*+,;=%'-]+|\b[0-9]{1,3}(?:\.[0-9]{1,3}){3}\b`,
		`(?i:\b[a-z][a-z-]*[a-z](?:\s+|\s*の版\s*)v?[0-9]+(?:\.[0-9]+)+)`,
		`決定\s*(?:ID|OK|NG)\b`,
	}, "|"))
	commentNotRefWords = regexp.MustCompile(`(?i)(決定\s*)?\b(?:utf|sha|iso|base|rfc|main|go|arm|amd|x86|http|impl|check|review|design|accept|publish|intake|retro)-[0-9]+`)
	commentDocumentRef = regexp.MustCompile(strings.Join([]string{
		`決定\s*(?:[A-Z]{1,3}[0-9]*(?:$|[^A-Za-z0-9_])|[a-z][a-z_-]*-[0-9])`,
		`(?:決定|指摘|PR|Issue)\s*[0-9]+(?:\s*$|\s*[^0-9\s件つ個本回%枚通人])|指摘\s*[（(]\s*[0-9]+\s*番`,
		`[（(]\s*(?:決定\s*)?[a-z][a-z_-]{2,}[a-z_]-[0-9]+(?:\s*[、,・]\s*(?:決定\s*)?[a-z][a-z_-]{2,}[a-z_]-[0-9]+)*\s*[）)]`,
		`\b(?:core-|issues/|ADR[- ]?)[0-9]+`,
		`\b[PTF]-[A-Z][A-Z0-9]*-[0-9]+`,
		`(?:設計書|仕様書|文書|契約)\s*の?\s*[0-9]+(?:\.[0-9]+)+`,
		`(?:設計書|仕様書)\s*の?\s*[0-9]+(?:\s*$|\s*[^0-9\s.件つ個本回%枚通])`,
		`(?:設計書|契約|要件定義書)の節\s*[0-9]`,
		`[0-9]+\s*章|§\s*[0-9]`,
		`(?:受け入れの条件|受け入れ|要件|要求)\s*[A-Z]{1,3}-?[0-9]+|\b(?:AC|REQ)-?[0-9]+|(?:要件|要求)\s*[a-z](?:$|[^A-Za-z0-9_])`,
		`(?:^|[^A-Za-z0-9&/\[])#[1-9][0-9]*(?:$|[^A-Za-z0-9])`,
		`(?:段階|波|フェーズ)\s*[0-9]+|第\s*[0-9]+\s*周`,
		`版\s*[0-9]+\.[0-9]+|\bv?[0-9]+\.[0-9]+\.[0-9]+`,
		`反例\s*[A-Z](?:$|[^A-Za-z])`,
	}, "|"))
)

func commentFindDocumentRef(text string) string {
	text = strings.Map(func(r rune) rune {
		if r == '＃' || r >= '０' && r <= '９' || r >= 'Ａ' && r <= 'Ｚ' || r >= 'ａ' && r <= 'ｚ' {
			return r - ('！' - '!')
		}
		return r
	}, text)
	// WHY: 住所や道具の版を先に外さないと、下の番号の式がその一部に当たる
	text = commentNotRefWords.ReplaceAllStringFunc(commentRefSkipped.ReplaceAllString(text, "_"), func(m string) string {
		if strings.HasPrefix(m, "決定") {
			return m
		}
		return "_"
	})
	return strings.TrimSpace(commentDocumentRef.FindString(text))
}

func commentDescribes(reason string) bool {
	if commentLabelHead.MatchString(reason) || commentBackReference.MatchString(reason) {
		return true
	}
	body := reason
	for {
		next := strings.TrimRight(commentClosingParen.ReplaceAllString(body, ""), "。 ")
		if next == body {
			break
		}
		body = next
	}
	// WHY: 前の文の「ない」まで原因に数えると、最後が写しの説明でも通る
	last := body[strings.LastIndex(body, "。")+1:]
	if commentCopyTail.MatchString(last) && !commentCauseMarker.MatchString(last) {
		return true
	}
	return !strings.Contains(body, "。") && commentNounTail.MatchString(body) && !commentCauseMarker.MatchString(body)
}

func commentWhyProblem(reason string) string {
	reason = strings.TrimSpace(reason)
	switch {
	case !hasReason(reason):
		return "WHY: の後が空"
	case utf8.RuneCountInString(reason) > commentWhyMax:
		return fmt.Sprintf("WHY: の後が%d字を超えた", commentWhyMax)
	case commentDescribes(reason):
		return "WHY: の後が、何かの説明になっている"
	}
	return ""
}

//declscope:shared
func checkCommentRefs(p *Program, _ Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		for _, group := range f.AST.Comments {
			for _, c := range group.List {
				if ref := commentFindDocumentRef(c.Text); ref != "" {
					out = append(out, p.report(f, c.Slash, "comment-no-refs", "文書の番号「"+ref+"」がある"))
				}
			}
		}
	}
	return out
}

// WHY: 指示の後ろに自由な文を許すと、WHY: を求める検査を通らない説明の抜け道になる
func declscopeCommentProblem(text string) string {
	m := declscopeComment.FindStringSubmatch(text)
	switch {
	case m == nil:
		return "declscope の指示の後ろに説明がある（理由は ` // WHY: <理由>` で書く）"
	case m[1] != "":
		return commentWhyProblem(m[2])
	}
	return ""
}

//declscope:shared
func checkComments(p *Program, cfg Config) []Violation {
	var out []Violation
	for _, f := range p.Files {
		used := map[string]int{}
		budget := cfg.NolintBudget[f.Path]
		for _, group := range f.AST.Comments {
			prose := 0
			for i, c := range group.List {
				switch {
				case c.Text == "//" && i+1 < len(group.List) && strings.HasPrefix(group.List[i+1].Text, "//declscope:"):
				case strings.HasPrefix(c.Text, "/*"):
					prose++
					out = append(out, p.report(f, c.Slash, "comment-why", "塊のコメント（/* … */）"))
				case strings.HasPrefix(c.Text, "//go:build "):
					if _, err := constraint.Parse(c.Text); err != nil || c.Slash > f.AST.Package {
						out = append(out, p.report(f, c.Slash, "comment-why", "//go:build は package の前に正しい制約の式だけを書く"))
					}
				case strings.HasPrefix(c.Text, "//go:generate "):
				case strings.HasPrefix(c.Text, "//go:embed "):
				case strings.HasPrefix(c.Text, "//declscope:"):
					if detail := declscopeCommentProblem(c.Text); detail != "" {
						out = append(out, p.report(f, c.Slash, "comment-why", detail))
					}
				case strings.HasPrefix(c.Text, "//nolint"):
					names, reasoned := parseNolint(c.Text)
					switch {
					case len(names) == 0:
						out = append(out, p.report(f, c.Slash, "comment-why", "規則名の無い //nolint"))
					case !reasoned:
						out = append(out, p.report(f, c.Slash, "comment-why", "理由の無い //nolint（同じ行に ` // WHY: <理由>` を書く）"))
					default:
						if detail := commentWhyProblem(trailingWhyComment.FindStringSubmatch(c.Text)[1]); detail != "" {
							out = append(out, p.report(f, c.Slash, "comment-why", detail))
						}
						for _, name := range names {
							used[name]++
							if used[name] > budget[name] {
								out = append(out, p.report(f, c.Slash, "comment-why",
									fmt.Sprintf("//nolint:%s の予算（%d）を超えた。理由を書いても予算は増えない", name, budget[name])))
							}
						}
					}
				default:
					prose++
					m := whyComment.FindStringSubmatch(c.Text)
					switch {
					case m == nil:
						out = append(out, p.report(f, c.Slash, "comment-why", "説明のコメント・コメントアウトしたコード"))
					case commentWhyProblem(m[1]) != "":
						out = append(out, p.report(f, c.Slash, "comment-why", commentWhyProblem(m[1])))
					}
				}
			}
			if prose > 1 {
				out = append(out, p.report(f, group.List[1].Slash, "comment-why", "コメントが2行以上続いている"))
			}
		}
	}
	return out
}

//declscope:shared
func whyCommentLines(p *Program, f *SourceFile) map[int]bool {
	lines := map[int]bool{}
	for _, group := range f.AST.Comments {
		for _, c := range group.List {
			if m := trailingWhyComment.FindStringSubmatch(c.Text); m != nil && hasReason(m[1]) {
				lines[p.Fset.Position(c.Slash).Line] = true
			}
		}
	}
	return lines
}
