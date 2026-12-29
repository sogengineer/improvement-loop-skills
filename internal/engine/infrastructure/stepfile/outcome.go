// WHY: 記録に書くのはランナーだけなので、包みは事実を結果のファイルに書いて終わる
package stepfile

import (
	"encoding/json"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

type Outcome struct {
	Format       int            `json:"format"`
	Lane         string         `json:"lane"`
	Token        int64          `json:"token"`
	Step         string         `json:"step"`
	Reason       string         `json:"reason"`
	Model        string         `json:"model,omitempty"`
	Usage        *OutcomeUsage  `json:"usage,omitempty"`
	UsageMissing string         `json:"usage_missing,omitempty"`
	WakeAt       string         `json:"wake_at,omitempty"`
	Refusal      []string       `json:"refusal,omitempty"`
	Reply        string         `json:"reply,omitempty"`
	Denied       []string       `json:"denied,omitempty"`
	Checks       []OutcomeCheck `json:"checks,omitempty"`
	StepResult   *result.Step   `json:"result,omitempty"`
}

type OutcomeUsage struct {
	Input  int64 `json:"input"`
	Output int64 `json:"output"`
	Cache  int64 `json:"cache"`
}

type OutcomeCheck struct {
	Check         string `json:"check"`
	Tree          string `json:"tree"`
	Passed        bool   `json:"passed"`
	TookMS        int64  `json:"took_ms"`
	FullRunReason string `json:"full_run_reason,omitempty"`
	Reused        bool   `json:"reused,omitempty"`
}

func EncodeOutcome(o Outcome) ([]byte, error) {
	o.Format = Format
	out, err := json.MarshalIndent(o, "", " ")
	if err != nil {
		return nil, message.Errorf("結果のファイルを作れない: %w", "Cannot create the result file: %w", err)
	}
	return out, nil
}

func DecodeOutcome(raw []byte) (Outcome, error) {
	var o Outcome
	if err := json.Unmarshal(raw, &o); err != nil {
		return Outcome{}, message.Errorf("結果のファイルを読めない: %w", "Cannot read the result file: %w", err)
	}
	if o.Format != Format {
		return Outcome{}, message.Errorf("結果のファイルの形の版 %d は、この実行ファイルの版 %d と違う", "The result file has format version %d, which differs from version %d of this binary", o.Format, Format)
	}
	return o, nil
}
