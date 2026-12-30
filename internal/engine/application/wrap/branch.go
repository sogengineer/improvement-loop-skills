//declscope:core

package wrap

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	branchPrefix = "feature/"
	labelMax     = 40
	hashLen      = 10
)

// WHY: 採否が名を決めたら feature/<名>。無い記録はレーンの名から作る（周を入れ、周をまたぐ名の再利用とぶつけない）
func ThemeBranch(o shape.Order) string {
	if o.Branch != "" {
		return branchPrefix + o.Branch
	}
	return branchPrefix + LaneName(progress.ThemeLane(o.Round, o.Theme))
}

func SliceBranch(o shape.Order) string {
	return branchPrefix + LaneName(progress.SliceLane(o.Round, o.Theme, o.Slice))
}

// WHY: 書く側と前の試行を読む側で名の作りが違うと、断られた返答が次の試行に届かない
func StepFile(dir, lane string, token int64, suffix string) string {
	return filepath.Join(dir, LaneName(lane)+"."+strconv.FormatInt(token, 10)+suffix)
}

const ResultSuffix = ".result.json"

const checkOutputSuffix = ".check.log"

// WHY: 直前の終わりだけを見ると、断った後に上限の待ちや時間切れが挟まったとき、断られた返答が消える
func (w *work) refused() (out shape.Outcome) {
	for _, e := range w.entries {
		switch {
		case e.Lane() != w.o.Lane || e.Kind() != domain.RunEnded || e.NotStarted():
		case e.Decision() != "" || e.Run().Step() != w.o.Step:
			out = shape.Outcome{}
		case e.Reason() == domain.ReplyRefused:
			out, _, _ = w.d.ReadOutcome(StepFile(filepath.Dir(w.o.ResultPath), e.Lane(), e.Token(), ResultSuffix)) // WHY: 読めなければ空のまま。1つ前の返答を渡すと、断った理由と食い違う
		}
	}
	return out
}

// WHY: 残す側と次の依頼文で名の作りが違うと、直すエージェントが無いファイルを指される
func CheckOutput(o shape.Order, token int64) string {
	return StepFile(filepath.Dir(o.ResultPath), o.Lane, token, checkOutputSuffix)
}

// WHY: ハッシュを外すと、字の置き換えで r1/a/b と r1/a-b や日本語のテーマどうしが同じ名になる
func LaneName(lane string) string {
	label := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' {
			return r
		}
		return '-'
	}, lane)
	sum := sha256.Sum256([]byte(lane))
	return label[:min(len(label), labelMax)] + "-" + hex.EncodeToString(sum[:])[:hashLen]
}
