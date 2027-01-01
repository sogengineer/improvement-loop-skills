//declscope:core

package videomake

import (
	"slices"
	"testing"
)

const (
	videoSha = "abc"
	orderSha = "sealed"
)

func pending(order Order) State {
	state, _ := NewState(nil, nil, nil).Ask("v1", NewTarget("loop", "o/r", 1), order)
	return state.Sealed("v1", orderSha).Headed("v1", "head1")
}

type claimed struct {
	id, sha, outcome, title, speaker, name string
	speed                                  float64
	path, video                            string
	decided                                []string
}

func madeClaim(order Order) claimed {
	out := claimed{
		id: "v1", sha: orderSha, outcome: "made", title: "エージェントが決めた題だよ", speaker: "1", name: "声B", speed: 1,
		path: "out/a.mp4", video: videoSha, decided: order.delegated(),
	}
	if order.title != "" {
		out.title = order.title
	}
	if order.speaker != "" {
		out.speaker, out.name = order.speaker, order.voiceName
	}
	if order.speed != 0 {
		out.speed = order.speed
	}
	return out
}

func (c claimed) report() *Report {
	used := NewOrder(nil, c.title, c.speaker, c.name, c.speed, nil)
	claim := NewJob(c.id, NewTarget("", "", 0), used).Sealed(c.sha).Filmed(c.path, c.video, []byte("頼んだこと・したこと・理由"))
	report := NewReport(c.outcome, claim, c.decided)
	return &report
}

func judged(order Order, claim claimed, size int64) (Job, Failure, bool) {
	return pending(order).Judge("v1", claim.report(), NewFile(size, videoSha))
}

func TestJudgeRejectsAnythingThatDiffersFromTheOrder(t *testing.T) {
	order := fixed()
	if _, failure, passed := judged(order, madeClaim(order), 1); !passed {
		t.Fatalf("注文どおりの結果を断った: %+v", failure)
	}
	cases := map[string]func(*claimed){
		"番号":     func(c *claimed) { c.id = "v0" },
		"指紋":     func(c *claimed) { c.sha = "other" },
		"指紋が無い":  func(c *claimed) { c.sha = "" },
		"題":      func(c *claimed) { c.title += "。" },
		"声の番号":   func(c *claimed) { c.speaker = "4" },
		"声の名前":   func(c *claimed) { c.name = "声B" },
		"速さ":     func(c *claimed) { c.speed = 1 },
		"動画の指紋":  func(c *claimed) { c.video = "x" },
		"できていない": func(c *claimed) { c.outcome = "unfinished" },
	}
	for name, change := range cases {
		claim := madeClaim(order)
		change(&claim)
		if _, _, passed := judged(order, claim, 1); passed {
			t.Errorf("%s が違うのに「できた」になった", name)
		}
	}
}

// WHY: おまかせの欄の組み合わせは少ないので、全部を回して抜けが通らないことを示す
func TestJudgeNeedsEveryDelegatedDecision(t *testing.T) {
	texts := []string{"audience.who", "audience.knows", "message", "include", "example"}
	for mask := 0; mask < 1<<(len(texts)+3); mask++ {
		var open []string
		for i, field := range texts {
			if mask&(1<<i) != 0 {
				open = append(open, field)
			}
		}
		title, speaker, name, speed := "一覧の読みが速くなりました", "3", "声A", 1.1
		if mask&(1<<len(texts)) != 0 {
			title = ""
		}
		if mask&(1<<(len(texts)+1)) != 0 {
			speaker, name = "", ""
		}
		if mask&(1<<(len(texts)+2)) != 0 {
			speed = 0
		}
		order := NewOrder(nil, title, speaker, name, speed, open)
		if _, failure, passed := judged(order, madeClaim(order), 1); !passed {
			t.Fatalf("組 %d を断った: %+v", mask, failure)
		}
		for drop, field := range order.delegated() {
			claim := madeClaim(order)
			claim.decided = slices.Delete(claim.decided, drop, drop+1)
			if _, _, passed := judged(order, claim, 1); passed {
				t.Fatalf("組 %d: %s が抜けても通った", mask, field)
			}
		}
	}
}

func TestJudgeKeepsWhatTheAgentReported(t *testing.T) {
	order := fixed()
	made, _, passed := judged(order, madeClaim(order), 1)
	if !passed {
		t.Fatal("違う所のある結果を断った")
	}
	if string(made.Notes()) != "頼んだこと・したこと・理由" || made.Head() != "head1" || made.Path() != "out/a.mp4" || made.Video() != videoSha ||
		string(made.Order().Raw()) != "fixed" {
		t.Errorf("控えが違う: %+v", made)
	}
}

// WHY: 大きさは結果の申告でなく実物で見る
func TestJudgeStopsAVideoOverTheLimit(t *testing.T) {
	order := allOpen()
	if _, _, passed := judged(order, madeClaim(order), MaxBytes); !passed {
		t.Error("上限ちょうどを断った")
	}
	_, failure, passed := judged(order, madeClaim(order), MaxBytes+1)
	if passed || failure.Kind() != KindTooLarge || failure.Field() != "video" {
		t.Errorf("上限を超えたのに理由が大きさでない: %v %+v", passed, failure)
	}
}

func TestJudgePassesNoVideoOutsideTheFolder(t *testing.T) {
	order := allOpen()
	for _, path := range []string{"../a.mp4", "out/../../a.mp4", "/etc/passwd", ""} {
		claim := madeClaim(order)
		claim.path = path
		if _, _, passed := judged(order, claim, 1); passed {
			t.Errorf("%q の結果が通った", path)
		}
	}
}

func TestJudgeCarriesTheReasonOfAFailedRun(t *testing.T) {
	order := allOpen()
	reason := NewFailure("voice_unavailable", "voice", "声が無い", false)
	claim := NewJob("v1", NewTarget("", "", 0), order).Sealed(orderSha).Failed(&reason)
	report := NewReport("failed", claim, nil)
	_, failure, passed := pending(order).Judge("v1", &report, NewFile(0, ""))
	if passed || failure != reason || failure.Message() != "声が無い" || failure.Resumable() {
		t.Errorf("理由が落ちた: %v %+v", passed, failure)
	}
	if _, failure, passed := pending(order).Judge("v1", nil, NewFile(0, "")); passed || failure.Kind() != KindNoResult || !failure.Resumable() {
		t.Errorf("結果が無いのに続けられない: %v %+v", passed, failure)
	}
	if _, _, passed := NewState(nil, nil, nil).Judge("v1", madeClaim(order).report(), NewFile(1, videoSha)); passed {
		t.Error("作りかけが無いのに通った")
	}
}
