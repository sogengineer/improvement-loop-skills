//declscope:core

// WHY: 決まりのファイルを別の場所に写すと、直したときに片方が古くなる
package skills

import (
	"embed"
	"io/fs"
)

const (
	CommentPolicy = "implement-with-evidence/references/comment-policy.md"
	UIPrinciples  = "ui-audit/references/ui-design-principles.md"
)

//go:embed implement-with-evidence/references/comment-policy.md ui-audit/references/ui-design-principles.md
var rules embed.FS

func Rules() fs.FS { return rules }
