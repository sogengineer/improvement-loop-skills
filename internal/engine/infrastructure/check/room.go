//declscope:core

package check

import (
	"context"
	"encoding/json"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	RoomName = "budget-command"

	roomLimit = domain.Minute
)

// WHY: 欄の欠けを 0 と読むと、残りが無いように見えて問うか、足りないのに問わない
type roomRow struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Value *int   `json:"value"`
	Limit *int   `json:"limit"`
}

type Room struct {
	Command string
	Env     []string
}

// WHY: 上限を超えた物があると終了コードが0でないので、終了コードでなく出力が読めるかで決める
func (r Room) Measure(ctx context.Context, cwd string) ([]result.Limit, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(roomLimit)*time.Millisecond)
	defer cancel()
	cmd := bounded.GroupCommand(ctx, "/bin/sh", "-c", r.Command)
	cmd.Dir, cmd.Env = cwd, r.Env
	out, _ := capture(cmd)
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, message.Errorf("%s が時間の上限（%d 分まで）で終わらない", "%s did not finish within the time limit (%d minutes at most)", RoomName, roomLimit/domain.Minute)
	}
	if limits, ok := roomLimits(out.Bytes()); ok {
		return limits, nil
	}
	if err != nil {
		return nil, message.Errorf("%s を回せないか、出力を読めない: %w", "Cannot run %s or read its output: %w", RoomName, err)
	}
	return nil, message.Errorf("%s の出力を読めない（id・label・value・limit を持つ物の並びの JSON にする）",
		"Cannot read the output of %s (it must be a JSON list of objects with id, label, value and limit)", RoomName)
}

func roomLimits(out []byte) ([]result.Limit, bool) {
	var rows []roomRow
	if json.Unmarshal(out, &rows) != nil || len(rows) == 0 {
		return nil, false
	}
	seen := map[string]bool{}
	limits := make([]result.Limit, 0, len(rows))
	for _, r := range rows {
		if r.ID == "" || r.Label == "" || r.Value == nil || r.Limit == nil || seen[r.ID] {
			return nil, false
		}
		seen[r.ID] = true
		limits = append(limits, result.Limit{ID: r.ID, Label: r.Label, Value: *r.Value, Limit: *r.Limit})
	}
	return limits, true
}
