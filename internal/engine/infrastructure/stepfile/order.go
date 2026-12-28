package stepfile

import (
	"encoding/json"
	"fmt"
	"time"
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
		return nil, fmt.Errorf("包みの入力を作れない: %w", err)
	}
	return out, nil
}

func DecodeOrder(raw []byte) (Order, error) {
	var o Order
	if err := json.Unmarshal(raw, &o); err != nil {
		return Order{}, fmt.Errorf("包みの入力を読めない: %w", err)
	}
	if o.Format != Format {
		return Order{}, fmt.Errorf("包みの入力の形の版 %d は、この実行ファイルの版 %d と違う", o.Format, Format)
	}
	return o, nil
}
