//declscope:core

package orderfile

import (
	"os"
	"path/filepath"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/stepfile"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type writer struct{}

func NewWriter() engine.OrderWriter {
	return writer{}
}

func (writer) Write(path string, o shape.Order, leaseUntil domain.Instant) error {
	raw, err := stepfile.EncodeOrder(stepfile.Order{Loop: o.Loop, Project: o.Project, Round: o.Round, Lane: o.Lane, Token: o.Token,
		Step: string(o.Step), Theme: o.Theme, Slice: o.Slice, Attempt: o.Attempt, Model: o.Model, Seat: o.Seat, Cwd: o.Cwd, Dirs: o.Dirs, Branch: o.Branch,
		LeaseUntil: time.UnixMilli(int64(leaseUntil)).UTC(), ResultPath: o.ResultPath})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return message.Errorf("入力のフォルダを作れない: %w", "Cannot create the input folder: %w", err)
	}
	return stepfile.Replace(path, raw)
}
