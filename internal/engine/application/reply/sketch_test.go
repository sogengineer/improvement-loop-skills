package reply

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestShapeCoversEveryStepAndHidesCollectedFields(t *testing.T) {
	for _, id := range domain.StepIDs() {
		text, ok := Sketch(id)
		if !ok || !strings.Contains(text, `"`+string(id)+`"`) || !strings.Contains(text, `"questions"?`) {
			t.Errorf("%s の返答の形が出ない: %q", id, text)
		}
	}
	implement, _ := Sketch(domain.StepImplement)
	if strings.Contains(implement, `"commits"`) || !strings.Contains(implement, `"handoff"`) || !strings.Contains(implement, `"fixed" | "rebutted"`) {
		t.Errorf("エンジンの集める欄が見本に出たか、エージェントの欄・値の選択肢が足りない:\n%s", implement)
	}
	if _, ok := Sketch(domain.StepID("nothing")); ok {
		t.Error("知らないステップの形が出た")
	}
}

// WHY: 場所の欄は、字数だけでは説明文や場所の並びを書かれ、1回目の返答がどのテーマでも断られた。場所だけ・1つ・何を起点にするかを、返答の見本そのものが伝える
func TestSketchTellsHowToWritePlaces(t *testing.T) {
	for id, wants := range map[domain.StepID][]string{
		domain.StepAccept: {"証拠のファイル1つの場所だけ", "作業の場所の根からの相対か絶対", "説明・複数の場所"},
		domain.StepDesign: {"リポジトリの根からの相対", "末尾が / ならその下の全部"},
	} {
		text, _ := Sketch(id)
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s の見本に %q が無い:\n%s", id, want, text)
			}
		}
	}
}
