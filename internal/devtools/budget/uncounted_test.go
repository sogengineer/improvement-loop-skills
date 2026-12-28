//declscope:core

package budget

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/devtools/checkplan"
)

// WHY: ここに足した所は行数の上限の外になるので、足すのは人が決めたときだけにする
var uncountedRoots = map[string]string{
	"tools/gorules": "自前の lint の行数の上限は外した（オーナー決定。CHANGELOG の 1.15.27）",
}

func uncountedUnder(file string, roots []string) bool {
	for _, root := range roots {
		if root == "." || file == root || strings.HasPrefix(file, root+"/") {
			return true
		}
	}
	return false
}

// WHY: lines のどの行にも数えない所に本番の Go を置けると、置き場を変えるだけで上限を避けられる
func TestEveryProductionGoFileIsCountedByALinesRow(t *testing.T) {
	tb, err := ReadTable(osRepo(), tableRel)
	if err != nil {
		t.Fatal(err)
	}
	files, err := checkplan.NewGit("../../..").Files()
	if err != nil {
		t.Fatal(err)
	}
	var roots []string
	for _, it := range tb.Items {
		if it.Count == "lines" && len(it.In) == 0 {
			roots = append(roots, ".")
		}
		if it.Count == "lines" {
			roots = append(roots, it.In...)
		}
	}
	for root := range uncountedRoots {
		roots = append(roots, root)
	}
	missing := map[string]int{}
	for _, f := range files {
		if isProductionGo(f) && !uncountedUnder(f, roots) {
			missing[strings.Join(strings.SplitN(f, "/", 3)[:2], "/")]++
		}
	}
	for dir, n := range missing {
		t.Errorf("%s の本番の Go（%d ファイル）が、%s のどの lines の行にも数えられていない。行を足すか、オーナーの決定で uncountedRoots に足す", dir, n, tableRel)
	}
}
