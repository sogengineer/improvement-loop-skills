// WHY: 比べる側が緩むと片方の版だけの変更が通るので、作り物の2つの版を1か所ずらして確かめる。
package gen

import (
	"strings"
	"testing"
)

const readmePairGuardEn = `English | [日本語](https://github.com/sogengineer/improvement-loop-skills/blob/main/packaging/npm/README.ja.md)
## Steps
Needs Node 18 or later.
Implement for 90 minutes, review for 60 minutes. A failure goes back to ③.
See [glossary](words.md) and [usage](https://github.com/sogengineer/improvement-loop-skills#readme).

| Case | Answer |
|---|---|
| failed | retried |

## End
`

const readmePairGuardJa = `[English](README.md) | 日本語
## ステップ
Node 18 以上が要る。
実装は 90 分、レビューは 60 分。失敗は③に戻る。
[用語集](words.md)と[使い方](https://github.com/sogengineer/improvement-loop-skills/blob/main/README.ja.md)を見る。

| 場合 | 答え |
|---|---|
| 失敗 | やり直す |

## 終わり
`

// WHY: 実物の README の文に結び付けると、意味の変わらない言い換えで落ちる。
func readmePairGuardDrift(t *testing.T, old, changed, want string) {
	t.Helper()
	// WHY: 版の行き来と使い方の行き先は設定で決まるので、npm の組の設定をそのまま使う。
	p := readmePairs[1]
	if got := readmePairCompare(p, readmePairGuardEn, readmePairGuardJa, ""); len(got) != 0 {
		t.Fatalf("そろった組は通る: %q", got)
	}
	if !strings.Contains(readmePairGuardEn, old) {
		t.Fatalf("ずらす元の文が無い: %q", old)
	}
	got := strings.Join(readmePairCompare(p, strings.Replace(readmePairGuardEn, old, changed, 1), readmePairGuardJa, ""), "\n")
	if !strings.Contains(got, want) {
		t.Errorf("%q を含む失敗が出ない: %q", want, got)
	}
}

func TestReadmeNpmStatesPrerequisites(t *testing.T) {
	text := readmePairRead(t, "packaging/npm/README.md")
	for _, need := range []string{"Node.js 18 or later", "GitHub repository"} {
		if !strings.Contains(text, need) {
			t.Errorf("packaging/npm/README.md に要る物が無い: %q", need)
		}
	}
}

func TestReadmeUsageLinkStaysInItsLanguage(t *testing.T) {
	readmePairGuardDrift(t, "skills#readme)", "skills/blob/main/README.ja.md)", "リンクの行き先")
}

func TestReadmeShortTableRowIsReported(t *testing.T) {
	readmePairGuardDrift(t, "failed | ", "failed ", "の表 が違う")
}

func TestReadmeSwappedLimitsAreReported(t *testing.T) {
	readmePairGuardDrift(t, "90 minutes, review for 60", "60 minutes, review for 90", "の数 が違う")
}

func TestReadmeTitledLinkIsReported(t *testing.T) {
	readmePairGuardDrift(t, "(words.md)", `(words.md) [Guide](guide.md "Guide")`, "リンクの行き先")
}

func TestReadmeUnclosedLanguageLinkIsReported(t *testing.T) {
	readmePairGuardDrift(t, "README.ja.md)", "README.ja.md", "版へのリンクが無い")
}

func TestReadmeCircledStepNumberIsReported(t *testing.T) {
	readmePairGuardDrift(t, "③", "②", "の数 が違う")
}

func TestReadmeReferenceLinkIsReported(t *testing.T) {
	readmePairGuardDrift(t, "## End\n", "[Guide][guide]\n\n[guide]: CONTRIBUTING.md\n## End\n", "リンクの行き先")
}

func TestReadmeLanguageImageIsReported(t *testing.T) {
	readmePairGuardDrift(t, "[日本語](", "![日本語](", "版へのリンクが無い")
}

func TestReadmeUnderlinedHeadingIsReported(t *testing.T) {
	readmePairGuardDrift(t, "## End\n", "## End\n\nTroubleshooting\n---\n", "下線の見出し")
}

func TestReadmeTildeFenceIsReported(t *testing.T) {
	readmePairGuardDrift(t, "## End\n", "## End\n\n~~~bash\nloopctl status\n~~~\n", "~~~ の囲み")
}

func TestReadmeIndentedCommandIsReported(t *testing.T) {
	readmePairGuardDrift(t, "## End\n", "## End\n\n    loopctl status\n", "字下げの囲み")
}

func TestReadmeNodeMinorVersionIsReported(t *testing.T) {
	readmePairGuardDrift(t, "18 or later", "18.1 or later", "の数 が違う")
}

func TestReadmeIndentedHeadingIsReported(t *testing.T) {
	readmePairGuardDrift(t, "## End\n", "## End\n\n  ## Troubleshooting\n", "見出し")
}

func TestReadmeUnclosedFenceIsReported(t *testing.T) {
	readmePairGuardDrift(t, "## End\n", "## End\n\n```bash\nloopctl status\n", "閉じていない")
}

func TestReadmeCommentedLanguageLinkIsReported(t *testing.T) {
	const link = "[日本語](https://github.com/sogengineer/improvement-loop-skills/blob/main/packaging/npm/README.ja.md)"
	readmePairGuardDrift(t, link, "<!-- "+link+" -->", "HTML のコメント")
}

func TestReadmeInvalidClosingFenceIsReported(t *testing.T) {
	readmePairGuardDrift(t, "## End\n", "## End\n\n```bash\nloopctl status\n```bash\n", "閉じる行")
}

func TestReadmeEscapedLanguageLinkIsReported(t *testing.T) {
	readmePairGuardDrift(t, "[日本語](", `\[日本語](`, "バックスラッシュ")
}

func TestReadmeSingleQuotedLinkIsReported(t *testing.T) {
	readmePairGuardDrift(t, "## End\n", "## End\n\n<a href='CONTRIBUTING.md'>Contributing</a>\n", "HTML の属性")
}

func TestReadmePipelessTableRowIsReported(t *testing.T) {
	readmePairGuardDrift(t, "| failed | retried |\n", "| failed | retried |\nOffline | Use the local copy\n", "の表 が違う")
}
