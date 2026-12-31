//declscope:core

package budget

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/devtools/budget/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/devtools/checkplan"
)

const (
	exitOK    = 0
	exitOver  = 1
	exitUsage = 2
	tableRel  = "internal/devtools/budget/budget.json"
)

type Result struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Value    int    `json:"value"`
	Limit    int    `json:"limit"`
	Exceeded bool   `json:"exceeded"`
	Deferred bool   `json:"deferred,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

func Measure(env Env, tb Table, cutover bool) ([]Result, error) {
	out := make([]Result, 0, len(tb.Items))
	for _, it := range tb.Items {
		r, err := counters[it.Count](env, it)
		if err != nil {
			return nil, fmt.Errorf("行 %s を数えられない: %w", it.ID, err)
		}
		res := Result{ID: it.ID, Label: it.Label, Value: r.Value, Limit: it.Limit, Detail: r.Detail}
		over := r.Value > it.Limit || r.Over
		res.Deferred = over && it.From == CutoverFrom && !cutover
		res.Exceeded = over && !res.Deferred
		out = append(out, res)
	}
	return out, nil
}

func Main(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("budget", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "リポジトリの根")
	asJSON := flags.Bool("json", false, "JSON で出す")
	cutover := flags.Bool("cutover", true, "切り替えの後から数える行（from が cutover）も落とす条件に数える。切り替えは済んだので既定で数える")
	if flags.Parse(args) != nil {
		return exitUsage
	}
	abs, err := filepath.Abs(*root)
	if err != nil {
		say(stderr, err.Error())
		return exitUsage
	}
	fsys := os.DirFS(abs)
	tb, err := ReadTable(fsys, tableRel)
	var files []string
	if err == nil {
		files, err = checkplan.NewGit(abs).Files()
	}
	if err == nil {
		listed := make(map[string]bool, len(files))
		for _, f := range files {
			listed[f] = true
		}
		var results []Result
		if results, err = Measure(Env{FS: fsys, Table: tableRel, Today: clock.Now().In(time.UTC), Listed: listed}, tb, *cutover); err == nil {
			return report(stdout, stderr, results, *asJSON)
		}
	}
	say(stderr, "loopctl dev budget: "+err.Error())
	return exitUsage
}

func report(stdout, stderr io.Writer, results []Result, asJSON bool) int {
	over := false
	for _, r := range results {
		over = over || r.Exceeded
	}
	if asJSON {
		data, err := json.MarshalIndent(results, "", " ")
		if err != nil {
			say(stderr, err.Error())
			return exitUsage
		}
		say(stdout, string(data))
	} else {
		for _, r := range results {
			say(stdout, line(r))
		}
		// WHY: 落ちた出力の抜粋は ✗ の行を拾う。表の途中の超えた行は抜粋に残らない
		for _, r := range results {
			if r.Exceeded {
				say(stdout, "✗ "+line(r))
			}
		}
	}
	if over {
		return exitOver
	}
	return exitOK
}

func line(r Result) string {
	mark := "ok"
	switch {
	case r.Exceeded:
		mark = "超えた"
	case r.Deferred:
		mark = "切り替えの後に判定"
	}
	text := fmt.Sprintf("%s\t%d\t%d\t%s\t%s", r.ID, r.Value, r.Limit, mark, r.Label)
	if r.Detail != "" {
		text += "（" + r.Detail + "）"
	}
	return text
}

func say(w io.Writer, text string) {
	_, _ = fmt.Fprintln(w, text) // WHY: 出力先に書けないときは知らせる先が無く、終了コードで伝える
}
