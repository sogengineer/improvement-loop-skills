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
	domain.StepIntake:    "f70738c1d1af5a2deb385cb9bf025291cfac2246883713eb253f4432cff7eb8d",
	domain.StepDesign:    "57fb43fb14f6417d71a8382ae4bc3b94cc6507c691f65a4725ce1233f7a3a27e",
	domain.StepImplement: "79d3448f23c25524aa0e798322fd63fb36a8eb8cf92dbcb7b7691375eefd58b5",
	domain.StepReview:    "7870726abc3b1441bbdf2872e9a3aacffe762f65edd3add2b4641c27798a9e4c",
	domain.StepAccept:    "343afad10f503ef9119487d6c62fd112abc576f13876de2b8e384964ebbab13a",
	domain.StepRetro:     "ce7475dd1367b08672fe119c348c696d7e0114a89e61a2b33d6b98ca4fbfadb7",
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
