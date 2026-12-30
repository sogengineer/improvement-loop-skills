//declscope:core

package pullflow

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
)

// WHY: 組み合わせは少ないので、乱数でなく全部を回して見落としが無いことを示す
func TestNoLostEditIsEverReportedAsNone(t *testing.T) {
	const human = "人の本文\n"
	kinds := map[string]func(string) string{
		"後ろに足す": func(b string) string { return b + "足した\n" },
		"前に足す":  func(b string) string { return "足した\n" + b },
		"全部替える": func(string) string { return "別の本文\n" },
		"消す":    func(string) string { return "" },
	}
	for _, act := range []string{"付ける", "差し替える", "外す"} {
		for kind, change := range kinds {
			for _, when := range []string{"無し", "読む前", "読んで書く間", "書いた後"} {
				for _, history := range []string{"読める", "読めない", "自分の行が無い"} {
					// WHY: 自分の行が見えず他人の行だけ増える形は、行の数では自分の行と見分けられない
					if history == "自分の行が無い" && (when == "読んで書く間" || when == "書いた後") {
						continue
					}
					name := strings.Join([]string{act, kind, when, history}, "/")
					f, hub, _ := newVideoFlow(human)
					if act != "付ける" {
						attachOnce(t, f, choose(t, f))
					}
					pick := ""
					if act != "外す" {
						pick = choose(t, f)
					}
					hub.noHistory, hub.silent = history == "読めない", history == "自分の行が無い"
					other := func() { hub.edit(change(hub.body)) }
					switch when {
					case "読む前":
						other()
					case "読んで書く間":
						hub.beforeWrite = other
					case "書いた後":
						hub.afterWrite = other
					}
					writes := hub.writes
					var job VideoJob
					if act == "外す" {
						job = remove(t, f)
					} else {
						job = attachOnce(t, f, pick)
					}
					if hub.writes > writes+1 {
						t.Errorf("%s: 書き戻した", name)
					}
					lost := when == "読んで書く間" && hub.writes > writes
					if lost && job.Others == pulls.VideoAlone {
						t.Errorf("%s: 消えた直しを見落とした %+v", name, job)
					}
					if history != "読める" && job.Result == pulls.VideoDone && hub.writes > writes && job.Others == pulls.VideoAlone {
						t.Errorf("%s: 確かめられないのに何も言わない %+v", name, job)
					}
					if history == "読める" && (when == "無し" || when == "読む前") && job.Others != pulls.VideoAlone {
						t.Errorf("%s: 直しが無いのに知らせた %+v", name, job)
					}
				}
			}
		}
	}
}
