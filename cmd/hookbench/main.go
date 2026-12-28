package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/sogengineer/improvement-loop-skills/cmd/hookbench/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/hooktest/hookcase"
)

const limit = 100 * time.Millisecond

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("hookbench", flag.ContinueOnError)
	flags.SetOutput(stderr)
	repo := flags.String("repo", ".", "リポジトリの根")
	count := flags.Int("n", 100, "フックごと・新旧ごとに起こす回数")
	loopctl := flags.String("loopctl", "", "測る loopctl の実行ファイル（空なら組み立てる）")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if err := bench(*repo, *loopctl, *count, stdout); err != nil {
		_, _ = fmt.Fprintln(stderr, "hookbench:", err) // WHY: 標準エラーに書けなければ終了コードだけで伝える
		return 1
	}
	return 0
}

type stats struct{ median, p95 time.Duration }

func percentile(sorted []time.Duration, p float64) time.Duration {
	i := int(float64(len(sorted))*p+0.999999) - 1
	if i < 0 {
		i = 0
	}
	return sorted[i]
}

func measure(argv []string, c hookcase.Case, tree string, base hookcase.Base, n int) (stats, error) {
	if err := c.Setup(tree, base); err != nil {
		return stats{}, err
	}
	input, env := c.Input(tree), c.Environ(tree, base)
	times := make([]time.Duration, 0, n)
	for i := 0; i < n; i++ {
		start := clock.Now()
		res, err := hookcase.Run(argv, input, env, tree)
		elapsed := clock.Now().Sub(start)
		if err != nil {
			return stats{}, err
		}
		if res.Code != 0 {
			return stats{}, fmt.Errorf("%s が終了コード %d で終わった: %s", c.Name, res.Code, res.Stderr)
		}
		times = append(times, elapsed)
	}
	sort.Slice(times, func(a, b int) bool { return times[a] < times[b] })
	return stats{median: percentile(times, 0.5), p95: percentile(times, 0.95)}, nil
}

func bench(repo, loopctl string, n int, w io.Writer) error {
	cases, err := hookcase.Load(repo)
	if err != nil {
		return err
	}
	ref, err := hookcase.BaseRef(repo)
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "hookbench-")
	if err != nil {
		return fmt.Errorf("作業の置き場を作れない: %w", err)
	}
	defer func() { _ = os.RemoveAll(work) }() // WHY: 一時の置き場を消せなくても測った結果は変わらない
	if work, err = filepath.EvalSymlinks(work); err != nil {
		return fmt.Errorf("作業の置き場を解けない: %w", err)
	}
	base, err := hookcase.Extract(repo, ref, filepath.Join(work, "base"), "tools/check_plan.py")
	if err != nil {
		return err
	}
	if loopctl == "" {
		if loopctl, err = hookcase.BuildLoopctl(repo, work); err != nil {
			return err
		}
	}
	picked := map[string]hookcase.Case{}
	for _, c := range cases {
		if _, ok := picked[c.Hook]; c.Bench && !ok {
			picked[c.Hook] = c
		}
	}
	failed := false
	_, _ = fmt.Fprintf(w, "base %s・回数 %d（ミリ秒）\n| フック | 新 中央値 | 新 95%% | 旧 中央値 | 旧 95%% | 0.1秒以内 | 旧より速い |\n|---|---|---|---|---|---|---|\n", base.Commit[:12], n) // WHY: 書けなければ下の判定の終了コードで伝える
	for _, hook := range hookcase.Hooks {
		c, ok := picked[hook]
		if !ok {
			return fmt.Errorf("%s に計測の典型の1件（bench）が無い", hook)
		}
		tree := filepath.Join(work, "tree-"+hook)
		gone, err := measure(hookcase.GoArgv(loopctl, hook), c, tree, base, n)
		if err != nil {
			return err
		}
		py, err := measure(hookcase.PythonArgv(base, hook), c, tree, base, n)
		if err != nil {
			return err
		}
		within, faster := gone.p95 <= limit, gone.median < py.median
		failed = failed || !within || !faster
		_, _ = fmt.Fprintf(w, "| %s | %.1f | %.1f | %.1f | %.1f | %v | %v |\n", hook, ms(gone.median), ms(gone.p95), ms(py.median), ms(py.p95), within, faster) // WHY: 書けなければ下の判定の終了コードで伝える
	}
	if failed {
		return fmt.Errorf("0.1秒以内か旧より速いかを満たさないフックがある")
	}
	return nil
}

func ms(d time.Duration) float64 {
	return float64(d) / float64(time.Millisecond)
}
