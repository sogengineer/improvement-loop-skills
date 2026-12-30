//declscope:core

package pulls

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

const (
	videoURL   = videoAsset + "0a1b2c"
	startMark  = "<!-- loop-board:video:start head=ab -->"
	fencedMark = "```\n" + startMark + "\n" + videoEnd + "\n```"
)

func humanBody(t *rapid.T, label string) string {
	chunks := rapid.SliceOfN(rapid.SampledFrom([]string{
		"", "text  ", "# 見出し", "<details>\n<summary>x</summary>\n\n</details>", "```mermaid\ngraph TD\n```", "~~~~\n```\n~~~~",
		"| a | b |\n|---|---|", fencedMark, "    " + startMark, "`" + videoEnd + "`", "\ufeff",
	}), 0, 8).Draw(t, label)
	eol := rapid.SampledFrom([]string{"\n", "\r\n"}).Draw(t, label+"eol")
	body := strings.ReplaceAll(strings.Join(chunks, "\n"), "\n", eol)
	return body + rapid.SampledFrom([]string{"", eol, eol + eol}).Draw(t, label+"tail")
}

func attachTo(t *rapid.T, body, head string) string {
	out, ok := WithVideo(body, head, "解説動画", "video.mp4")
	if !ok {
		t.Fatalf("断った: %q", body)
	}
	return out
}

func TestAttachingThenRemovingGivesBackTheSameBytes(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		body := humanBody(t, "body")
		back, ok := WithoutVideo(attachTo(t, body, "ab"))
		if !ok || back != body {
			t.Fatalf("%q -> %q", body, back)
		}
	})
}

func TestReplacingNeverTouchesWhatIsOutsideTheMarks(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		before, after := humanBody(t, "before"), humanBody(t, "after")
		if before != "" && !strings.HasSuffix(before, "\n") {
			before += "\n"
		}
		old := startMark + "\nold\n" + videoEnd
		got := attachTo(t, before+old+"\n"+after, "cd")
		if !strings.HasPrefix(got, before+videoPrefix+"start head=cd -->") || !strings.HasSuffix(got, videoEnd+"\n"+after) {
			t.Fatalf("%q", got)
		}
	})
}

func TestAttachingTwiceLeavesOneBlock(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		body := humanBody(t, "body")
		once := attachTo(t, body, "ab")
		if twice := attachTo(t, once, "cd"); twice != attachTo(t, body, "cd") {
			t.Fatalf("%q", twice)
		}
	})
}

func TestTheBlockHasOnlyTheHeadingAndTheVideo(t *testing.T) {
	for heading, want := range map[string]string{
		"解説動画":            startMark + "\n## 解説動画\n\n![](v.mp4)\n\n" + videoEnd + "\nbody",
		"Explainer video": startMark + "\n## Explainer video\n\n![](v.mp4)\n\n" + videoEnd + "\nbody",
	} {
		if got, _ := WithVideo("body", "ab", heading, "v.mp4"); got != want {
			t.Errorf("%q", got)
		}
	}
}

func TestBrokenMarksAreNeverRewritten(t *testing.T) {
	pair := startMark + "\n" + videoEnd + "\n"
	for name, body := range map[string]string{
		"始まりだけ":      startMark + "\n",
		"終わりだけ":      videoEnd + "\n",
		"2組":         pair + pair,
		"逆順":         videoEnd + "\n" + startMark + "\n",
		"形崩れ":        "<!-- loop-board:video:start -->\n" + videoEnd,
		"閉じない囲みに終わり": startMark + "\n```\n" + videoEnd + "\n",
	} {
		state, _ := VideoIn(body)
		with, attached := WithVideo(body, "ab", "h", "v.mp4")
		without, removed := WithoutVideo(body)
		if state != VideoBroken || attached || removed || with != body || without != body {
			t.Errorf("%s: %s %v %v", name, state, attached, removed)
		}
	}
}

func TestOnlyAURLParagraphCountsAsAttached(t *testing.T) {
	block := func(inside string) string {
		return startMark + "\n## 解説動画\n\n" + inside + "\n\n" + videoEnd + "\n"
	}
	for inside, want := range map[string]VideoState{
		videoURL:                    VideoAttached,
		"![](v.mp4)":                VideoPartial,
		"see " + videoURL:           VideoPartial,
		videoURL + "\nmore":         VideoPartial,
		"https://example.com/a.mp4": VideoPartial,
	} {
		state, url := VideoIn(block(inside))
		if state != want || (want == VideoAttached) != (url == videoURL) {
			t.Errorf("%q: %s %q", inside, state, url)
		}
	}
	if state, _ := VideoIn(fencedMark); state != VideoNone {
		t.Error("囲みの中の目印を数えた", state)
	}
}

func TestOnlyANonEmptyMP4WithinTheLimitIsAccepted(t *testing.T) {
	mp4, mov := []byte("\x00\x00\x00\x18ftypisom"), []byte("\x00\x00\x00\x14ftypqt  ")
	for _, one := range []struct {
		size  int64
		start []byte
		want  VideoRefusal
	}{
		{1, mp4, VideoAccepted},
		{VideoSizeLimit, mp4, VideoAccepted},
		{VideoSizeLimit + 1, mp4, VideoTooLarge},
		{0, nil, VideoEmpty},
		{9, []byte("not video"), VideoNotMP4},
		{20, mov, VideoNotMP4},
		{100, []byte("GIF89a-------"), VideoNotMP4},
	} {
		if got := CheckVideoFile(one.size, one.start); got != one.want {
			t.Errorf("%d %q: %q", one.size, one.start, got)
		}
	}
}
