//declscope:namespace templates

package templates

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/brief"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/reply"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func languageBrief(t *testing.T, id domain.StepID, l message.Language) string {
	t.Helper()
	in := agentInputs(id)
	in.Language = l
	text, err := brief.Render(id, in)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestAnEnglishBriefDiffersOnlyInTheLanguageLines(t *testing.T) {
	for _, row := range step.Table() {
		if row.Template() == "" {
			continue
		}
		id := row.ID()
		ja, unset := languageBrief(t, id, message.Japanese), languageBrief(t, id, "")
		if ja != unset {
			t.Errorf("%s: 欄の無い設定が ja と違う", id)
		}
		jaSketch, _ := reply.Sketch(id)
		enSketch, _ := reply.SketchIn(id, message.English)
		want := strings.Replace(ja, jaSketch, enSketch, 1)
		if id == domain.StepAccept {
			want = strings.Replace(want, sampleOf(t, "pull_body"), sampleOf(t, brief.EnglishPullBodyTemplate), 1)
		}
		for _, pair := range [][2]string{{"。日本語で書く。", "。英語で書く。"}, {"コミットメッセージは日本語で", "コミットメッセージは英語で"}, {"label が「作りを見直す」", "label が「Rework the design」"}, {"です・ます調の短い文", "平易な英語の短い文"}, {"2,000字まで", "4,000字まで"}} {
			want = strings.Replace(want, pair[0], pair[1], 1)
		}
		if got := languageBrief(t, id, message.English); got != want {
			t.Errorf("%s の英語の依頼文が、挙げた行の外でも違う:\n%s", id, got)
		}
	}
}

// WHY: 言語を足す前の依頼文の指紋。ja どうしの比較では、共通の文が両方で変わっても気付けない
var japaneseBriefs = map[domain.StepID]string{
	domain.StepIntake:    "61bcf6883afdd5b33fdfa6ab237af461a8f6c96c876bc93ce6f3d5bc32b83929",
	domain.StepDesign:    "95aff90fbf08673242c637dbf16c87ed85d35f4db11781bf391256e71a1a97ad",
	domain.StepImplement: "4f4cbcab15933ab71ae17ecda3580bff5985b3fe1be862464609ce42c3d3aa30",
	domain.StepReview:    "4e5825608289d12569a6a2a0e8917cf5ad1f1f11dcb880d4173f2c77d30e6af0",
	domain.StepAccept:    "e000ea75590c51bbe3b82c923a82d0bd7f07dd1dedd4aaa1b227403a53f511d2",
	domain.StepRetro:     "d4c18109bd92b7262895e82ebcb0aa16dbe39243e01c0274a804c7247d964718",
}

func TestTheJapaneseBriefIsUnchangedByTheLanguage(t *testing.T) {
	for _, row := range step.Table() {
		if row.Template() == "" {
			continue
		}
		for _, l := range []message.Language{message.Japanese, ""} {
			sum := sha256.Sum256([]byte(languageBrief(t, row.ID(), l)))
			if got := hex.EncodeToString(sum[:]); got != japaneseBriefs[row.ID()] {
				t.Errorf("%s（%q）の依頼文が変わった。意図した直しなら指紋を %s にする", row.ID(), l, got)
			}
		}
	}
}

func TestTheJapaneseBriefKeepsItsLanguageLines(t *testing.T) {
	text := languageBrief(t, domain.StepImplement, message.Japanese)
	for _, want := range []string{"結果を下の「返答の形」で返す。日本語で書く。\n", "- コミットメッセージは日本語で書き、", "label が「作りを見直す」の選択肢を入れる。"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q が無い", want)
		}
	}
}

func sampleOf(t *testing.T, name string) string {
	t.Helper()
	raw, err := New().Text(name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimRight(raw, "\n")
}

func TestTheJapaneseAcceptBriefKeepsItsBodyLines(t *testing.T) {
	text := languageBrief(t, domain.StepAccept, message.Japanese)
	for _, want := range []string{"- です・ます調の短い文と箇条で書く。表は使わない。", "空行を除いて30行・2,000字までにする。\n", "## 残した指摘\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q が無い", want)
		}
	}
}

func TestTheEnglishPullBodySampleIsTheOnlyEnglishTemplateAndHasNoJapanese(t *testing.T) {
	entries, err := fs.ReadDir(files, "english")
	if err != nil || len(entries) != 1 || entries[0].Name() != "pull_body.md" {
		t.Fatalf("english/ には見本1つだけを置く: %v %v", entries, err)
	}
	if found := regexp.MustCompile(`[\p{Han}\p{Hiragana}\p{Katakana}、。「」（）]`).FindAllString(sampleOf(t, brief.EnglishPullBodyTemplate), -1); len(found) > 0 {
		t.Errorf("英語の見本に日本語がある: %q", found)
	}
}

func TestTheSampleInTheEnglishAcceptBriefPassesTheEnglishBodyCheck(t *testing.T) {
	sample := sampleOf(t, brief.EnglishPullBodyTemplate)
	if !strings.Contains(languageBrief(t, domain.StepAccept, message.English), sample) {
		t.Fatal("受け入れの依頼文に英語の見本が無い")
	}
	if problems := wrap.EnglishPullBodyProblems(sample, 1, nil, func(string) bool { return true }); len(problems) != 0 {
		t.Errorf("見本の形が本文の検査に通らない: %q", problems)
	}
}

func TestTheChoiceAskedByTheEnglishBriefPassesTheCheck(t *testing.T) {
	asked := regexp.MustCompile(`label が「([^」]+)」`).FindStringSubmatch(languageBrief(t, domain.StepDesign, message.English))
	if asked == nil {
		t.Fatal("依頼文に直しの選択肢が無い")
	}
	question := "```loop-result\n" + `{"questions":[{"id":"q1","kind":"repair","title":"How to fix the gap?","premise":"A reply can be lost.","choices":[{"id":"rework","label":"` +
		asked[1] + `","effect":"The design changes."},{"id":"patch","label":"Patch it","effect":"One case is fixed."}],"recommended":"rework","why":"It keeps coming back."}]}` + "\n```"
	if _, problems := reply.CheckEnglish(domain.StepDesign, question); len(problems) > 0 {
		t.Errorf("依頼文の字を入れた問いを断った: %v", problems)
	}
}
