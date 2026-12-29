// WHY: 比べる側が緩むと片方の版だけの変更が通るので、実物の README を1か所ずらして確かめる。
package gen

import (
	"strings"
	"testing"
)

func readmePairGuardDrift(t *testing.T, at int, old, changed, want string) {
	t.Helper()
	p := readmePairs[at]
	en := readmePairRead(t, p.enPath)
	if !strings.Contains(en, old) {
		t.Fatalf("%s にずらす元の文が無い: %q", p.enPath, old)
	}
	version := ""
	if m := readmePairBadge.FindStringSubmatch(en); m != nil {
		version = m[1]
	}
	got := strings.Join(readmePairCompare(p, strings.Replace(en, old, changed, 1), readmePairRead(t, p.jaPath), version), "\n")
	if !strings.Contains(got, want) {
		t.Errorf("%q を含む失敗が出ない: %q", want, got)
	}
}

func TestReadmeNpmStatesPrerequisites(t *testing.T) {
	text := readmePairRead(t, "packaging/npm/README.md")
	for _, need := range []string{"Node.js 18 or later", "GitHub repository you can write to"} {
		if !strings.Contains(text, need) {
			t.Errorf("packaging/npm/README.md に要る物が無い: %q", need)
		}
	}
}

func TestReadmeUsageLinkStaysInItsLanguage(t *testing.T) {
	readmePairGuardDrift(t, 1, "improvement-loop-skills#readme", "improvement-loop-skills/blob/main/README.ja.md", "リンクの行き先")
}

func TestReadmeShortTableRowIsReported(t *testing.T) {
	readmePairGuardDrift(t, 0, "no reason is left behind | ", "no reason is left behind ", "の表 が違う")
}

func TestReadmeSwappedLimitsAreReported(t *testing.T) {
	readmePairGuardDrift(t, 0, "90 minutes for implementation, 60 minutes", "60 minutes for implementation, 90 minutes", "の数 が違う")
}

func TestReadmeTitledLinkIsReported(t *testing.T) {
	readmePairGuardDrift(t, 0, "[glossary](GLOSSARY.md).", `[glossary](GLOSSARY.md). [Guide](CONTRIBUTING.md "Guide")`, "リンクの行き先")
}
