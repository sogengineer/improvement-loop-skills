//declscope:core

package gen

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"pgregory.net/rapid"
)

const samplePath = "../../engine/interface/contractcli/testdata/contract.json"

func sample(t testing.TB) []byte {
	t.Helper()
	data, err := os.ReadFile(samplePath)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func doc(body string) string {
	return "# 見出し\n\n<!-- gen:steps -->\n" + body + "<!-- /gen:steps -->\n\n後ろの文\n"
}

func TestStaleBlockIsReportedThenFixed(t *testing.T) {
	src := func() ([]byte, error) { return sample(t), nil }
	fsys := fstest.MapFS{"doc/a.md": {Data: []byte(doc("古い表\n"))}, "doc/b.md": {Data: []byte("差し込み口の無い文書\n")}}
	stale, err := Run(fsys, src, nil)
	if err != nil || len(stale) != 1 || !strings.Contains(stale[0], "doc/a.md") {
		t.Fatalf("古い文書を1つだけ見つける: %v %v", stale, err)
	}
	written := map[string][]byte{}
	if _, err := Run(fsys, src, func(rel string, data []byte) error { written[rel] = data; return nil }); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(written["doc/a.md"]), "| `intake` | `round` | `agent` |") || strings.Contains(string(written["doc/a.md"]), "古い表") {
		t.Fatalf("表が契約から作られていない:\n%s", written["doc/a.md"])
	}
	fixed := fstest.MapFS{"doc/a.md": {Data: written["doc/a.md"]}}
	if again, err := Run(fixed, src, nil); err != nil || len(again) != 0 {
		t.Fatalf("書き直した後は最新: %v %v", again, err)
	}
}

func TestBrokenMarksAreRefused(t *testing.T) {
	src := func() ([]byte, error) { return sample(t), nil }
	for name, text := range map[string]string{
		"知らない差し込み口": "<!-- gen:nothing -->\nx\n<!-- /gen:nothing -->\n",
		"閉じが無い":     "<!-- gen:steps -->\nx\n",
	} {
		if _, err := Run(fstest.MapFS{"a.md": {Data: []byte(text)}}, src, nil); err == nil {
			t.Fatalf("%s は落とす", name)
		}
	}
}

func TestReplaceIsIdempotentAndKeepsOutside(t *testing.T) {
	c, err := DecodeContract(sample(t))
	if err != nil {
		t.Fatal(err)
	}
	blocks := Blocks(c)
	names := BlockNames()
	rapid.Check(t, func(t *rapid.T) {
		name := rapid.SampledFrom(names).Draw(t, "name")
		head := rapid.StringMatching(`[あ-ん a-z\n]{0,20}`).Draw(t, "head")
		tail := rapid.StringMatching(`[あ-ん a-z\n]{0,20}`).Draw(t, "tail")
		text := head + "<!-- gen:" + name + " -->\nold\n<!-- /gen:" + name + " -->\n" + tail
		once, err := Replace(text, blocks)
		if err != nil {
			t.Fatal(err)
		}
		twice, err := Replace(once, blocks)
		if err != nil || once != twice {
			t.Fatalf("2回目で変わった: %v", err)
		}
		if !strings.HasPrefix(once, head) || !strings.HasSuffix(once, tail) || !strings.Contains(once, blocks[name]) {
			t.Fatalf("差し込み口の外が変わったか、中身が入っていない:\n%s", once)
		}
	})
}

func TestGlossaryTableMustMatchTerms(t *testing.T) {
	table := "## 主な言葉\n\n| 言葉 | 英語 | 定義 | 今の言い方 |\n|---|---|---|---|\n| ループ | `Loop` | 定義 | 置き場 |\n| 工程 | — | 定義 | 工程 |\n\n## 意味が割れていた言葉の分け方\n"
	terms := `{"terms":[{"term":"ループ","english":"Loop","old":"置き場","ban":[]},{"term":"工程","english":"","old":"工程","ban":[]}]}`
	good := fstest.MapFS{"GLOSSARY.md": {Data: []byte(table)}, "tools/glossary/terms.json": {Data: []byte(terms)}}
	if got := GlossaryProblems(good); len(got) != 0 {
		t.Fatalf("合っている表を落とした: %v", got)
	}
	bad := fstest.MapFS{"GLOSSARY.md": {Data: []byte(strings.Replace(table, "置き場", "置き場所", 1))}, "tools/glossary/terms.json": {Data: []byte(terms)}}
	if got := GlossaryProblems(bad); len(got) != 1 {
		t.Fatalf("食い違いを見つける: %v", got)
	}
}

func TestRealRepoGeneratedFilesAreFresh(t *testing.T) {
	var out, errs bytes.Buffer
	if code := Main([]string{"--check", "--root", "../../.."}, &out, &errs); code != exitOK {
		t.Fatalf("リポジトリの生成物が古い（%d）: %s %s", code, out.String(), errs.String())
	}
}

func TestContractFromCLIMatchesSample(t *testing.T) {
	got, err := ContractFromCLI()
	if err != nil || !bytes.Equal(got, sample(t)) {
		t.Fatalf("loopctl contract の出力が見本と違う: %v", err)
	}
}
