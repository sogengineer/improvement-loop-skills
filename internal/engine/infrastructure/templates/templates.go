// WHY: 実行ファイルに埋め込まず外から読むと、走っているループの雛形が途中で入れ替わる
package templates

import (
	"embed"
	"io/fs"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/brief"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

//go:embed text/*.md english/*.md principles.md
var files embed.FS

type embedded struct{ files fs.FS }

func New() brief.TemplateSource {
	return embedded{files: files}
}

func (e embedded) Text(name string) (string, error) {
	path := "text/" + name + ".md"
	if name == brief.EnglishPullBodyTemplate || name == brief.PrinciplesTemplate {
		path = name + ".md"
	}
	raw, err := fs.ReadFile(e.files, path)
	if err != nil {
		return "", message.Errorf("雛形 %s が無い: %w", "There is no template %s: %w", name, err)
	}
	return string(raw), nil
}
