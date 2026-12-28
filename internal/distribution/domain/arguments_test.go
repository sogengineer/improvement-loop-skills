//declscope:core

package domain

import (
	"flag"
	"io"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func readAfterWords(args []string) (config, lane string, rest []string, err error) {
	words := 1
	if args[0] == "runner" && len(args) > 1 && slices.Contains([]string{"instruct", "status", "resume", "service"}, args[1]) {
		words = 2
	}
	tail := args[words:]
	if words == 2 && args[1] == "service" && len(tail) > 0 && !strings.HasPrefix(tail[0], "-") {
		tail = append(append([]string{}, tail[1:]...), tail[0])
	}
	flags := flag.NewFlagSet("x", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	c := flags.String("config", "", "")
	l := flags.String("lane", "", "")
	err = flags.Parse(tail)
	return *c, *l, flags.Args(), err
}

func TestAnInsertedConfigIsReadTogetherWithEveryGivenArgument(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		head := rapid.SampledFrom([][]string{
			{"answer"}, {"metrics"}, {"runner"}, {"start"}, {"status"}, {"steer"},
			{"runner", "instruct"}, {"runner", "status"}, {"runner", "resume"}, {"runner", "service"},
			{"runner", "service", "install"}, {"runner", "service", "plist"},
		}).Draw(t, "head")
		lane := rapid.SampledFrom([]string{"", "r1/T1"}).Draw(t, "lane")
		last := rapid.SampledFrom([]string{"", "retry", "halt"}).Draw(t, "last")
		args := append([]string{}, head...)
		if lane != "" {
			args = append(args, "--lane", lane)
		}
		if last != "" {
			args = append(args, last)
		}
		config := "/" + rapid.StringMatching(`[a-z ]{1,10}`).Draw(t, "config")
		if _, written := ConfigArgument(args); written {
			t.Fatalf("書いていないのに有ると読んだ %q", args)
		}
		out := WithConfig(args, config)
		got, gotLane, rest, err := readAfterWords(out)
		if err != nil || got != config || gotLane != lane {
			t.Fatalf("%q → %q: 設定 %q レーン %q %v", args, out, got, gotLane, err)
		}
		if last != "" && !slices.Contains(rest, last) {
			t.Fatalf("%q → %q: 語 %q が消えた", args, out, last)
		}
		if found, written := ConfigArgument(out); !written || found != config {
			t.Fatalf("足した設定を読めない %q", out)
		}
	})
}

func TestEveryWayOfWritingTheConfigIsRecognised(t *testing.T) {
	for _, args := range [][]string{{"status", "--config", "c"}, {"status", "-config", "c"}, {"status", "--config=c"}, {"status", "-config=c"}} {
		if config, written := ConfigArgument(args); !written || config != "c" {
			t.Errorf("%q を読めない %q %v", args, config, written)
		}
	}
	for _, args := range [][]string{{"init"}, {"hook"}, {}} {
		if TakesLoop(args) {
			t.Errorf("%q はループを取らない", args)
		}
	}
}
