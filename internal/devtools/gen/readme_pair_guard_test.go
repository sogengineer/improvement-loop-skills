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

func readmePairGuardDrift(t *testing.T, old, changed, want string) {
	t.Helper()
	en, ja := readmePairRead(t, "README.md"), readmePairRead(t, "README.ja.md")
	if !strings.Contains(en, old) {
		t.Fatalf("ずらす元の文が無い: %q", old)
	}
	got := strings.Join(readmePairCompare(readmePairs[0], strings.Replace(en, old, changed, 1), ja, readmePairGuardVersion(t)), "\n")
	if !strings.Contains(got, want) {
		t.Errorf("%q を含む失敗が出ない: %q", want, got)
	}
}

func TestReadmeLanguageLinkInHTMLBlockIsReported(t *testing.T) {
	readmePairGuardDrift(t, "<div align=\"center\">\n\n", "<div align=\"center\">\n", "もう一方の版へのリンク")
}

func TestReadmeQuotedCommandIsReported(t *testing.T) {
	readmePairGuardDrift(t, "## License\n", "> ```bash\n> loopctl status\n> ```\n\n## License\n", "README.md が控えと違う。README.ja.md")
}

func TestReadmeStaleBadgeIsReported(t *testing.T) {
	readmePairGuardDrift(t, "![version "+readmePairGuardVersion(t), "![version 0.0.1", "版のバッジ")
}

func TestReadmeNpmStatesPrerequisites(t *testing.T) {
	text := readmePairRead(t, "packaging/npm/README.md")
	for _, need := range []string{"Node.js 18 or later", "GitHub repository"} {
		if !strings.Contains(text, need) {
			t.Errorf("packaging/npm/README.md に要る物が無い: %q", need)
		}
	}
}
