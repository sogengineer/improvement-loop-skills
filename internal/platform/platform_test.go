package platform

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

func TestTheFourSupportedPairsPass(t *testing.T) {
	for _, target := range Supported {
		if err := Check(target.OS, target.Arch, false); err != nil {
			t.Errorf("%s/%s が断られた: %v", target.OS, target.Arch, err)
		}
	}
	if len(Supported) != 4 {
		t.Fatalf("対象の組が4つでない: %v", Supported)
	}
}

func TestAnUnsupportedPairStopsWithTheWayToChooseTheBinary(t *testing.T) {
	for _, pair := range [][2]string{{"windows", "amd64"}, {"linux", "386"}, {"freebsd", "arm64"}} {
		err := Check(pair[0], pair[1], false)
		var mismatch *MismatchError
		if !errors.As(err, &mismatch) {
			t.Fatalf("%v が通った: %v", pair, err)
		}
		text := Advice(mismatch.Running, mismatch.Want, mismatch.Rosetta)
		if mismatch.Running != (Target{OS: pair[0], Arch: pair[1]}) || mismatch.Rosetta {
			t.Errorf("%v の判定が違う: %+v", pair, mismatch)
		}
		for _, want := range []string{pair[0] + "/" + pair[1], "loopctl-darwin-arm64", "loopctl-darwin-amd64", "loopctl-linux-arm64", "loopctl-linux-amd64", "uname -s", "uname -m", "PATH"} {
			if !strings.Contains(text, want) {
				t.Errorf("%v の文に %q が無い: %s", pair, want, text)
			}
		}
	}
}

func TestAnAmd64BinaryUnderRosettaStopsAndNamesTheArm64Binary(t *testing.T) {
	err := Check("darwin", "amd64", true)
	var mismatch *MismatchError
	if !errors.As(err, &mismatch) || !mismatch.Rosetta {
		t.Fatalf("Rosetta の下の amd64 が通った: %v", err)
	}
	if mismatch.Want != (Target{OS: "darwin", Arch: "arm64"}) {
		t.Errorf("置く実行ファイルが arm64 でない: %+v", mismatch)
	}
	text := Advice(mismatch.Running, mismatch.Want, mismatch.Rosetta)
	for _, want := range []string{"Rosetta", "loopctl-darwin-amd64", "この機械には loopctl-darwin-arm64 を置く", "arm64 版の Node で npm install -g improvement-loop@latest を流す"} {
		if !strings.Contains(text, want) {
			t.Errorf("文に %q が無い: %s", want, text)
		}
	}
	if err := Check("darwin", "arm64", true); err != nil {
		t.Errorf("arm64 の実行ファイルは訳されないので通る: %v", err)
	}
}

func TestTheAdviceIsSpokenInBothLanguages(t *testing.T) {
	japanese := regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。「」（）・]`)
	for _, c := range []struct {
		goos, goarch string
		translated   bool
	}{{"windows", "amd64", false}, {"darwin", "amd64", true}} {
		var mismatch *MismatchError
		if !errors.As(Check(c.goos, c.goarch, c.translated), &mismatch) {
			t.Fatalf("%+v が通った", c)
		}
		ja, en := mismatch.Text().In(message.Japanese), mismatch.Text().In(message.English)
		if ja != Advice(mismatch.Running, mismatch.Want, mismatch.Rosetta) || japanese.MatchString(en) || !strings.Contains(en, "loopctl-linux-arm64, loopctl-linux-amd64.") {
			t.Errorf("%+v: %q %q", c, ja, en)
		}
	}
}
