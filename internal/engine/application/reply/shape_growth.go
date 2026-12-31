// WHY: 上限のコマンドの無いループの返答の形は1字も変えられないので、growth を足した形を別に組む
package reply

import (
	"slices"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type ShapeGrowthOption int

// WHY: 上限のコマンドを書いたループだけが growth を受ける。数えられた回に欠けを断るのは包み
const ShapeGrowthAsked ShapeGrowthOption = 1

//declscope:shared
func shapeGrowthOf(known shape, id domain.StepID, asked bool) shape {
	if !asked || id != domain.StepDesign {
		return known
	}
	known.body.fields = append(slices.Clone(known.body.fields), optional("growth", listOfObjects("id",
		required("id", prose(shortMax)),
		required("amount", number()))))
	return known
}

//declscope:shared
func shapeGrowthWanted(opts []ShapeGrowthOption) bool { return slices.Contains(opts, ShapeGrowthAsked) }
