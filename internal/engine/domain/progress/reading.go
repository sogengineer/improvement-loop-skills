package progress

import "github.com/sogengineer/improvement-loop-skills/internal/record/domain"

// WHY: domain は encoding/json を使えないので、結果の字の中の事実は読める側がこの値にして渡す
type Reading struct {
	themes   []Adopted
	slices   []Slice
	criteria []string
	tree     string
	mainHead string
	state    string
	commits  int
	unbound  bool
}

func NewIntakeReading(themes []Adopted) Reading {
	return Reading{themes: append([]Adopted(nil), themes...)}
}

func NewDesignReading(slices []Slice, criteria []string) Reading {
	return Reading{slices: append([]Slice(nil), slices...), criteria: append([]string(nil), criteria...)}
}

func NewImplementReading(commits int) Reading {
	return Reading{commits: commits}
}

func NewTreeReading(tree string) Reading {
	return Reading{tree: tree}
}

func NewPublishReading(tree, mainHead, state string) Reading {
	return Reading{tree: tree, mainHead: mainHead, state: state}
}

// WHY: 特定の穴を残すかの問いで、ステップの承認（DB の形の変更など）まで得たことにしない
func NewNarrowAskReading() Reading { return Reading{unbound: true} }

func (r Reading) MainHead() string { return r.mainHead }
func (r Reading) State() string    { return r.state }
func (r Reading) Unbound() bool    { return r.unbound }

func (r Reading) Themes() []Adopted { return append([]Adopted(nil), r.themes...) }

// WHY: nil を空の並びにすると、分けを読んでいない行で進みの畳みが前の分けを消す
func (r Reading) Slices() []Slice {
	if r.slices == nil {
		return nil
	}
	return append([]Slice{}, r.slices...)
}

func (r Reading) Criteria() []string { return append([]string(nil), r.criteria...) }
func (r Reading) Tree() string       { return r.tree }
func (r Reading) Commits() int       { return r.commits }

type Readings func(e domain.Entry) Reading
