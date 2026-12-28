//declscope:core

package gen

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/interface/contractcli"
)

const (
	exitOK    = 0
	exitStale = 1
	exitUsage = 2
	glossary  = "GLOSSARY.md"
	termsFile = "tools/glossary/terms.json"
)

type Source func() ([]byte, error)

type Sink func(rel string, data []byte) error

func ContractFromCLI() ([]byte, error) {
	var out, errs bytes.Buffer
	if code := contractcli.Main(nil, &out, &errs); code != 0 {
		return nil, fmt.Errorf("loopctl contract が落ちた: %s", strings.TrimSpace(errs.String()))
	}
	return out.Bytes(), nil
}

func markdownFiles(fsys fs.FS) ([]string, error) {
	var out []string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules" || d.Name() == ".claude" || d.Name() == "testdata"):
			return fs.SkipDir
		case !d.IsDir() && strings.HasSuffix(p, ".md"):
			out = append(out, p)
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

func Run(fsys fs.FS, src Source, write Sink) ([]string, error) {
	data, err := src()
	if err != nil {
		return nil, err
	}
	contract, err := DecodeContract(data)
	if err != nil {
		return nil, err
	}
	blocks := Blocks(contract)
	files, err := markdownFiles(fsys)
	if err != nil {
		return nil, fmt.Errorf("文書をたどれない: %w", err)
	}
	var stale []string
	for _, rel := range files {
		old, err := fs.ReadFile(fsys, rel)
		if err != nil {
			return nil, fmt.Errorf("%s を読めない: %w", rel, err)
		}
		if !bytes.Contains(old, []byte(openMark)) {
			continue
		}
		next, err := Replace(string(old), blocks)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
		if next == string(old) {
			continue
		}
		stale = append(stale, rel+" が契約と食い違う")
		if write != nil {
			if err := write(rel, []byte(next)); err != nil {
				return nil, fmt.Errorf("%s を書けない: %w", rel, err)
			}
		}
	}
	return append(stale, GlossaryProblems(fsys)...), nil
}

type term struct {
	Term    string `json:"term"`
	English string `json:"english"`
	Old     string `json:"old"`
}

func GlossaryProblems(fsys fs.FS) []string {
	raw, err := fs.ReadFile(fsys, termsFile)
	text, err2 := fs.ReadFile(fsys, glossary)
	if err != nil || err2 != nil {
		return nil
	}
	var data struct {
		Terms []term `json:"terms"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return []string{termsFile + " を読めない: " + err.Error()}
	}
	rows := tableRows(string(text))
	if len(rows) != len(data.Terms) {
		return []string{fmt.Sprintf("%s の「主な言葉」の表が %d 行で、%s は %d 語（表を直したらデータも直す）", glossary, len(rows), termsFile, len(data.Terms))}
	}
	var out []string
	for i, row := range rows {
		if row != data.Terms[i] {
			out = append(out, fmt.Sprintf("%s の「主な言葉」の %d 行目（%s）が %s と食い違う", glossary, i+1, row.Term, termsFile))
		}
	}
	return out
}

func tableRows(text string) []term {
	start := strings.Index(text, "## 主な言葉")
	end := strings.Index(text, "## 意味が割れていた言葉")
	if start < 0 || end < start {
		return nil
	}
	var rows []term
	for _, line := range strings.Split(text[start:end], "\n") {
		if !strings.HasPrefix(line, "|") || strings.HasPrefix(line, "|---") || strings.HasPrefix(line, "| 言葉") {
			continue
		}
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), " | ")
		if len(cells) < 4 {
			continue
		}
		english := strings.Trim(strings.TrimSpace(cells[1]), "`")
		if strings.TrimSpace(cells[1]) == "—" {
			english = ""
		}
		rows = append(rows, term{Term: strings.TrimSpace(cells[0]), English: english, Old: strings.TrimSpace(cells[3])})
	}
	return rows
}

func Main(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("gen", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "リポジトリの根")
	check := flags.Bool("check", false, "書かずに、古い生成物があれば終了コード1にする")
	if flags.Parse(args) != nil {
		return exitUsage
	}
	abs, err := filepath.Abs(*root)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err) // WHY: 標準エラーに書けないときは知らせる先が無く、終了コードで伝える
		return exitUsage
	}
	var sink Sink
	if !*check {
		sink = func(rel string, data []byte) error {
			return os.WriteFile(filepath.Join(abs, filepath.FromSlash(rel)), data, 0o644)
		}
	}
	problems, err := Run(os.DirFS(abs), ContractFromCLI, sink)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "loopctl dev gen: "+err.Error()) // WHY: 標準エラーに書けないときは知らせる先が無く、終了コードで伝える
		return exitUsage
	}
	for _, p := range problems {
		_, _ = fmt.Fprintln(stdout, "- "+p) // WHY: 出力先に書けないときは知らせる先が無く、終了コードで伝える
	}
	if len(problems) > 0 && (*check || len(GlossaryProblems(os.DirFS(abs))) > 0) {
		return exitStale
	}
	return exitOK
}
