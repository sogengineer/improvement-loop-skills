package contractcli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

const (
	sheetGolden   = "testdata/contract.json"
	sheetGlossary = "../../../../tools/glossary/terms.json"
)

func TestContractMatchesTheSample(t *testing.T) {
	want, err := os.ReadFile(sheetGolden)
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Main(nil, &stdout, &stderr); code != exitOK {
		t.Fatalf("終了コード %d: %s", code, stderr.String())
	}
	if !bytes.Equal(stdout.Bytes(), want) {
		t.Fatalf("契約が見本（%s）と違う。レーンどうしの契約を変えるときは、契約の文書を先に直し、見本を `go run ./cmd/loopctl contract` で作り直す", sheetGolden)
	}
}

func TestContractNamesAreInTheGlossary(t *testing.T) {
	raw, err := os.ReadFile(filepath.FromSlash(sheetGlossary))
	if err != nil {
		t.Fatal(err)
	}
	var glossary struct {
		Terms []struct {
			English string `json:"english"`
		} `json:"terms"`
	}
	if err := json.Unmarshal(raw, &glossary); err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, term := range glossary.Terms {
		known[term.English] = true
	}
	out, err := render()
	if err != nil {
		t.Fatal(err)
	}
	var s sheet
	if err := json.Unmarshal(out, &s); err != nil {
		t.Fatal(err)
	}
	names := append([]string(nil), s.EntryKinds...)
	for _, d := range s.GateDecisions {
		names = append(names, d.ID)
	}
	for _, row := range s.Steps {
		names = append(names, row.ID)
	}
	const wantNames = 11 + 5 + 8
	if len(names) != wantNames {
		t.Errorf("行の種類・通過判定の値・ステップの id は合わせて %d。今は %d", wantNames, len(names))
	}
	for _, name := range names {
		if !known[name] {
			t.Errorf("%q が用語集のデータ（tools/glossary/terms.json）の英語の列に無い。先に用語集に足す", name)
		}
	}
}

func TestContractSamplesCoverEveryKindAndStep(t *testing.T) {
	out, err := render()
	if err != nil {
		t.Fatal(err)
	}
	var s sheet
	if err := json.Unmarshal(out, &s); err != nil {
		t.Fatal(err)
	}
	kinds, results := map[string]bool{}, map[string]bool{}
	for _, raw := range s.RecordSamples {
		var head struct {
			Kind string `json:"kind"`
		}
		if err := json.Unmarshal(raw, &head); err != nil {
			t.Fatal(err)
		}
		kinds[head.Kind] = true
	}
	for _, raw := range s.OutcomeSamples {
		var head struct {
			Step       string                     `json:"step"`
			StepResult map[string]json.RawMessage `json:"result"`
		}
		if err := json.Unmarshal(raw, &head); err != nil {
			t.Fatal(err)
		}
		if _, ok := head.StepResult[head.Step]; ok {
			results[head.Step] = true
		}
	}
	for _, kind := range s.EntryKinds {
		if !kinds[kind] {
			t.Errorf("記録の行の種類 %s の見本が無い", kind)
		}
	}
	for _, row := range s.Steps {
		if !results[row.ID] {
			t.Errorf("ステップ %s の結果の見本が無い", row.ID)
		}
	}
}
