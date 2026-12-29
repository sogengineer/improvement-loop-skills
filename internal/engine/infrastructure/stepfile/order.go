package stepfile

import (
	"encoding/json"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

type Order struct {
	Format     int       `json:"format"`
	Loop       string    `json:"loop"`
	Project    string    `json:"project"`
	Round      int       `json:"round"`
	Lane       string    `json:"lane"`
	Token      int64     `json:"token"`
	Step       string    `json:"step"`
	Theme      string    `json:"theme,omitempty"`
	Slice      string    `json:"slice,omitempty"`
	Branch     string    `json:"branch,omitempty"`
	Attempt    int       `json:"attempt"`
	Model      string    `json:"model,omitempty"`
	Seat       string    `json:"seat,omitempty"`
	Cwd        string    `json:"cwd"`
	Dirs       []string  `json:"dirs,omitempty"`
	LeaseUntil time.Time `json:"lease_until"`
	ResultPath string    `json:"result_path"`
}

func EncodeOrder(o Order) ([]byte, error) {
	o.Format = Format
	out, err := json.MarshalIndent(o, "", " ")
	if err != nil {
		return nil, message.Errorf("包みの入力を作れない: %w", "Cannot create the input for the step wrapper: %w", err)
	}
	return out, nil
}

func DecodeOrder(raw []byte) (Order, error) {
	var o Order
	if err := json.Unmarshal(raw, &o); err != nil {
		return Order{}, message.Errorf("包みの入力を読めない: %w", "Cannot read the input for the step wrapper: %w", err)
	}
	if o.Format != Format {
		return Order{}, message.Errorf("包みの入力の形の版 %d は、この実行ファイルの版 %d と違う", "The step wrapper input has format version %d, which differs from version %d of this binary", o.Format, Format)
	}
	return o, nil
}
