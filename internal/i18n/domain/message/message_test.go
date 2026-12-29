//declscope:core

package message_test

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

func TestATagIsReadWithItsRegionAndEncoding(t *testing.T) {
	for tag, want := range map[string]message.Language{
		"ja": message.Japanese, "ja-JP": message.Japanese, "ja_JP.UTF-8": message.Japanese, "JA_jp": message.Japanese, "ja.UTF-8": message.Japanese,
		"en": message.English, "en-US": message.English, "en_GB.UTF-8": message.English, "en@x": message.English,
		"": "", "C": "", "C.UTF-8": "", "POSIX": "", "jav": "", "eng": "", "fr_FR.UTF-8": "", "zh-Hans-JP": "",
	} {
		if got, ok := message.NewLanguage(tag); got != want || ok != (want != "") {
			t.Errorf("%q: %q %v", tag, got, ok)
		}
	}
}

func spokenAs(t *testing.T, text message.Text, ja, en string) {
	t.Helper()
	if text.In(message.Japanese) != ja || text.In(message.English) != en {
		t.Errorf("%q・%q（期待 %q・%q）", text.In(message.Japanese), text.In(message.English), ja, en)
	}
}

func TestATextAndItsPartsAreSpokenInOneLanguage(t *testing.T) {
	cause := message.Errorf("鍵が無い", "The key is missing")
	text := message.New("%s（%d件・100%%）: %v", "%[1]s (%[2]d, 100%%): %[3]v", message.New("要求", "requests"), 2, cause)
	spokenAs(t, text, "要求（2件・100%）: 鍵が無い", "requests (2, 100%): The key is missing")
}

func TestAnErrorKeepsItsCauseAndSpeaksBothLanguages(t *testing.T) {
	missing := message.Errorf("%s が無い: %w", "%s is missing: %w", "a.yaml", fs.ErrNotExist)
	err := message.Errorf("設定を読めない: %w", "Cannot read the settings: %w", missing)
	if !errors.Is(err, fs.ErrNotExist) || !errors.Is(err, missing) {
		t.Fatal("原因まで届かない")
	}
	spokenAs(t, message.FromError(err), "設定を読めない: a.yaml が無い: file does not exist", "Cannot read the settings: a.yaml is missing: file does not exist")
}

func TestAnErrorWithoutAPairIsShownWhole(t *testing.T) {
	inner := message.Errorf("権限が無い", "No permission")
	for whole, err := range map[string]error{
		"組の無い誤り":       errors.New("組の無い誤り"),
		"外側の説明: 権限が無い": fmt.Errorf("外側の説明: %w", inner),
		"権限が無い\n権限が無い": errors.Join(inner, inner),
	} {
		spokenAs(t, message.FromError(err), whole, whole)
	}
}
