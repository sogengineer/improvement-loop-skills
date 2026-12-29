//declscope:core

package publish

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

var japanese = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}（）「」、。・]`)

func TestTheBundledScriptRefusesInTheLanguageOfTheLoop(t *testing.T) {
	const url = "https://example.test/pr/5"
	for name, c := range map[string]struct {
		arrange      func(outlet)
		existingOnly bool
		ja, en       string
	}{
		"feature/ でないブランチ": {func(o outlet) { git(t, o.wt, o.env, "checkout", "-q", "-b", "develop") }, false,
			"feature/ で始まるブランチでないので、push しない: develop", "Not pushing: the branch does not start with feature/: develop"},
		"ブランチの外": {func(o outlet) { git(t, o.wt, o.env, "checkout", "-q", "--detach") }, false,
			"feature/ で始まるブランチでないので、push しない: （ブランチの外）", "Not pushing: the branch does not start with feature/: (not on a branch)"},
		"コミットしていない変更": {func(o outlet) { o.put(t, filepath.Join(o.wt, "c.txt"), "c\n") }, false,
			"コミットしていない変更があるので、push しない:\n?? c.txt", "Not pushing: there are uncommitted changes:\n?? c.txt"},
		"進んだコミットが無い": {func(o outlet) { git(t, o.wt, o.env, "checkout", "-q", "-b", "feature/y", "main") }, false,
			"origin/main より進んだコミットが無いので、PR にする物が無い", "No commits ahead of origin/main, so there is nothing to open a PR for"},
		"取り込み先を替えた PR": {func(o outlet) { o.put(t, filepath.Join(o.dir, "pr"), "5 OPEN true develop\n") }, false,
			"PR の取り込み先を人が develop に替えたので、push しない（設定は main）: " + url, "Not pushing: someone changed the PR base to develop (the setting is main): " + url},
		"draft を外した PR": {func(o outlet) {
			o.put(t, filepath.Join(o.dir, "pr"), "5 OPEN false main\n")
			git(t, o.wt, o.env, "push", "-q", "origin", "feature/x")
			git(t, o.wt, o.env, "commit", "-q", "--allow-empty", "-m", "more work")
		}, false,
			"人が draft を外した PR なので、main の取り込みのほかは push しない: " + url, "Someone marked the PR ready for review, so only merges of main are pushed: " + url},
		"閉じた PR": {func(o outlet) { o.put(t, filepath.Join(o.dir, "pr"), "5 CLOSED true main\n") }, true,
			"開いている PR がもう無い（人がマージしたか閉じた）", "The open PR is gone (someone merged or closed it)"},
	} {
		for language, want := range map[string]string{"": c.ja, "ja": c.ja, "en": c.en} {
			o := setup(t)
			c.arrange(o)
			pub := NewPublisher(filepath.Join(o.dir, "..", "bin", "gh"), "", o.wt, "main", append(o.env, "PUBLISH_LANGUAGE="+language))
			_, err := pub.Publish(context.Background(), "feature/x", "題", "本文", c.existingOnly)
			var refused *wrap.RefusedError
			if !errors.As(err, &refused) || refused.Text != want {
				t.Errorf("%s %q: %v（期待 %q）", name, language, err, want)
			}
		}
	}
}

func speaks(t *testing.T, err error, ja, en string) {
	t.Helper()
	if err == nil {
		t.Errorf("誤りが無い（期待 %q）", ja)
		return
	}
	got := message.FromError(err)
	if !strings.HasPrefix(got.In(message.Japanese), ja) || !strings.HasPrefix(got.In(message.English), en) || japanese.MatchString(got.In(message.English)) {
		t.Errorf("%q・%q（期待 %q・%q）", got.In(message.Japanese), got.In(message.English), ja, en)
	}
}

func TestPublishErrorsSpeakBothLanguages(t *testing.T) {
	ctx := context.Background()
	command := func(body string) string {
		p := filepath.Join(t.TempDir(), "gh")
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	publisherOf := func(gh, script string) wrap.PublishPort {
		return NewPublisher(command(gh), script, t.TempDir(), "main", nil)
	}

	_, _, _, err := publisherOf("echo down >&2; exit 1", "").Pull(ctx, "feature/x")
	speaks(t, err, "PR の一覧を聞けない: gh pr list ", "Cannot list the pull requests: gh pr list ")
	if got := message.FromError(err); !strings.Contains(got.In(message.Japanese), " が落ちた: ") || !strings.Contains(got.In(message.English), " failed: ") {
		t.Errorf("gh の失敗: %v", got)
	}
	_, _, _, err = publisherOf("echo nonsense", "").Pull(ctx, "feature/x")
	speaks(t, err, "PR の一覧を読めない: ", "Cannot read the list of pull requests: ")
	_, err = publisherOf("echo nonsense", "").CI(ctx, "abc")
	speaks(t, err, "gh の返り repos/", "Cannot read the gh output of repos/")

	failing := filepath.Join(t.TempDir(), "publish.sh")
	quiet := filepath.Join(t.TempDir(), "publish.sh")
	for path, body := range map[string]string{failing: "echo boom >&2; exit 1", quiet: "exit 0"} {
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_, err = publisherOf("echo '[]'", failing).Publish(ctx, "feature/x", "題", "本文", false)
	speaks(t, err, "出し口が失敗した: ", "The publish command failed: ")
	_, err = publisherOf("echo '[]'", quiet).Publish(ctx, "feature/x", "題", "本文", false)
	speaks(t, err, "公開の後も PR が見つからない", "No pull request was found after publishing")

	pub := publisherOf("echo '[]'", quiet)
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "none"))
	_, err = pub.Publish(ctx, "feature/x", "題", "本文", false)
	speaks(t, err, "本文の置き場を作れない: ", "Cannot create a folder for the body: ")
}
