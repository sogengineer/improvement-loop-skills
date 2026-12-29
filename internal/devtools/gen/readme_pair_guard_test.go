// WHY: 比べる側が緩むと片方の版だけの変更が通るので、実物の版を1か所ずらして確かめる。
package gen

import (
	"encoding/json"
	"strings"
	"testing"
)

//declscope:shared
func readmePairGuardVersion(t *testing.T) string {
	t.Helper()
	var plugin struct{ Version string }
	if err := json.Unmarshal([]byte(readmePairRead(t, ".claude-plugin/plugin.json")), &plugin); err != nil {
		t.Fatal(err)
	}
	return plugin.Version
}

// WHY: 見出しや言い回しを目印にすると、両方の版をそろえて直しただけでこの試験が落ちる。
func readmePairGuardDrift(t *testing.T, shift func(en string) string, want string) {
	t.Helper()
	en, ja := readmePairRead(t, "README.md"), readmePairRead(t, "README.ja.md")
	changed := shift(en)
	if changed == en {
		t.Fatal("版をずらせていない")
	}
	got := strings.Join(readmePairCompare(readmePairs[0], changed, ja, readmePairGuardVersion(t)), "\n")
	if !strings.Contains(got, want) {
		t.Errorf("%q を含む失敗が出ない: %q", want, got)
	}
}

func TestReadmeLanguageLinkInHTMLBlockIsReported(t *testing.T) {
	head := readmePairs[0].enHead
	readmePairGuardDrift(t, func(en string) string {
		return strings.Replace(en, head, strings.TrimSuffix(head, "\n"), 1)
	}, "もう一方の版へのリンク")
}

func TestReadmeQuotedCommandIsReported(t *testing.T) {
	readmePairGuardDrift(t, func(en string) string {
		return en + "\n> ```bash\n> loopctl status\n> ```\n"
	}, "README.md が控えと違う。README.ja.md")
}

func TestReadmeStaleBadgeIsReported(t *testing.T) {
	readmePairGuardDrift(t, func(en string) string {
		return readmePairBadge.ReplaceAllString(en, "${1}0.0.1${3}0.0.1-")
	}, "版のバッジ")
}
