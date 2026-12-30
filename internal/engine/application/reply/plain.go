package reply

import (
	"regexp"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

var (
	plainPathPattern   = regexp.MustCompile(`(^|[\s（(「])/[A-Za-z0-9_.-]+|[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+`)
	plainFilePattern   = regexp.MustCompile(`[A-Za-z0-9_-]+\.(go|md|py|ts|tsx|json|yaml|yml|toml|txt|sh|tla|lean)\b`)
	plainHashPattern   = regexp.MustCompile(`\b[0-9a-f]{7,64}\b`)
	plainNumberPattern = regexp.MustCompile(`#[0-9]+`)
	plainTokenPattern  = regexp.MustCompile(`[A-Za-z0-9][A-Za-z0-9_.-]*[A-Za-z0-9]|[A-Za-z0-9]`)
	plainCamelPattern  = regexp.MustCompile(`[a-z][A-Z]`)
	plainLetterPattern = regexp.MustCompile(`[A-Za-z]`)
	plainDigitPattern  = regexp.MustCompile(`[0-9]`)
	// WHY: 英語は記号の検査を通さないので、大文字のハッシュと日本語で挙げない拡張子もここで止める
	plainEnglishHashPattern = regexp.MustCompile(`(?i)\b[0-9a-f]{7,64}\b`)
	plainEnglishFilePattern = regexp.MustCompile(`(?i)[A-Za-z0-9_-]+\.(go|md|py|ts|tsx|js|jsx|mjs|cjs|json|yaml|yml|toml|txt|sh|tla|lean|css|scss|html|sql|rs|java|kt|rb|php|swift|cpp|vue|xml|ini|env|mod|sum|lock|csv|log|proto|cfg|conf)\b`)
	// WHY: Next.js や Chart.js は製品の名で、ファイルの名と数えると普通の英語の問いが届かない
	plainProductPattern = regexp.MustCompile(`\A[A-Z][A-Za-z0-9]*\.js\z`)
)

var plainCommonWords = map[string]bool{
	"GitHub": true, "GitLab": true, "JavaScript": true, "TypeScript": true, "macOS": true, "iOS": true,
	"PostgreSQL": true, "MySQL": true, "SQLite": true, "OAuth": true, "UTF-8": true, "Node.js": true,
}

// WHY: 全角の英数は半角にそろえてから見る（全角で書いて記号の検査を抜けさせない）
func plainHalfWidth(s string) string {
	const fullOffset = 0xFEE0
	return strings.Map(func(r rune) rune {
		if (r >= '０' && r <= '９') || (r >= 'Ａ' && r <= 'Ｚ') || (r >= 'ａ' && r <= 'ｚ') {
			return r - fullOffset
		}
		return r
	}, s)
}

func plainIsSymbolToken(token string) bool {
	if plainCommonWords[token] || !plainLetterPattern.MatchString(token) {
		return false
	}
	return strings.ContainsAny(token, "_.-0123456789") || plainCamelPattern.MatchString(token)
}

//declscope:shared(test)
func plainIsHash(token string) bool {
	return plainLetterPattern.MatchString(token) && plainDigitPattern.MatchString(token)
}

//declscope:shared
func plainProblems(label, sentence string) []message.Text {
	return plainFindings(label, sentence, plainLookup{plainPathPattern.FindString, plainFilePattern.FindString, plainHashPattern}, true)
}

// WHY: 英語は true/false・v2・Read-only が普通の語で、日本語の見方だと問いが人に届かない
//
//declscope:shared
func plainEnglishProblems(label, sentence string) []message.Text {
	return plainFindings(label, sentence, plainLookup{plainEnglishPath, plainEnglishFile, plainEnglishHashPattern}, false)
}

func plainEnglishFile(sentence string) string {
	for _, name := range plainEnglishFilePattern.FindAllString(sentence, -1) {
		if !plainCommonWords[name] && !plainProductPattern.MatchString(name) {
			return name
		}
	}
	return ""
}

// WHY: パス・ファイルの名・ハッシュの見分け方は言語で違うので、組にして渡す
type plainLookup struct {
	path, file func(string) string
	hash       *regexp.Regexp
}

func plainEnglishPath(sentence string) string {
	for _, word := range strings.Fields(sentence) {
		bare := strings.TrimLeft(word, "([{<\"'*“‘（「『")
		if (len(bare) > 1 && bare[0] == '/') || strings.Count(bare, "/") > 1 {
			return bare
		}
	}
	return ""
}

func plainFindings(label, sentence string, look plainLookup, symbols bool) []message.Text {
	plain := plainHalfWidth(sentence)
	var problems []message.Text
	add := func(what any, found string) {
		problems = append(problems, message.New("%s に%s「%s」がある（人が読む文には普通の言葉で書く）",
			"%s contains %s: %s (write text for people in plain words)", label, what, found))
	}
	if strings.Contains(plain, "`") {
		add(message.New("コードの囲み", "a code mark"), "`")
	}
	if found := look.path(plain); found != "" {
		add(message.New("パス", "a path"), strings.TrimSpace(found))
	} else if found := look.file(plain); found != "" {
		add(message.New("ファイルの名前", "a file name"), found)
	}
	for _, hit := range look.hash.FindAllString(plain, -1) {
		if plainIsHash(hit) {
			add(message.New("ハッシュ", "a hash"), hit)
			break
		}
	}
	if found := plainNumberPattern.FindString(plain); found != "" {
		add(message.New("番号の記号", "a number reference"), found)
	}
	if !symbols {
		return problems
	}
	for _, token := range plainTokenPattern.FindAllString(plain, -1) {
		if plainIsSymbolToken(token) && (!plainHashPattern.MatchString(token) || !plainIsHash(token)) {
			add("記号", token)
			break
		}
	}
	return problems
}
