//declscope:core

package orderfile

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/stepfile"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

var ErrFormat = errors.New("入力の形の版がこの実行ファイルと違う")

func Read(path string) (shape.Order, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return shape.Order{}, fmt.Errorf("入力のファイルを読めない: %w", err)
	}
	var head struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return shape.Order{}, fmt.Errorf("入力のファイルを読めない: %w", err)
	}
	if head.Format != stepfile.Format {
		return shape.Order{}, ErrFormat
	}
	o, err := stepfile.DecodeOrder(raw)
	if err != nil {
		return shape.Order{}, err
	}
	return shape.Order{
		Loop: o.Loop, Project: o.Project, Round: o.Round, Lane: o.Lane, Token: o.Token, Step: domain.StepID(o.Step),
		Theme: o.Theme, Slice: o.Slice, Attempt: o.Attempt, Model: o.Model, Seat: o.Seat, Cwd: o.Cwd, Dirs: o.Dirs, Branch: o.Branch, ResultPath: o.ResultPath,
	}, nil
}
