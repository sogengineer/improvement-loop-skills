//declscope:core

package makeflow

import "github.com/sogengineer/improvement-loop-skills/internal/board/domain/videomake"

// WHY: board.jsonl は Approve の追記だけの記録で、動画は最新の状態1つだけが要るので分ける
type Store interface {
	// WHY: 状態を読んで置き換える操作は、別のプロセスとも1つずつにする
	Gate() (release func(), err error)
	Load() (videomake.State, error)
	// WHY: 1回の置き換えにしないと、落ちたときに前の動画と次の動画の両方を失う
	Save(videomake.State) error
	// WHY: 返す指紋は、渡した注文の物。状態に控えて照らす
	Open(id string, order videomake.Order) (sha string, err error)
	Jobs() ([]string, error)
	Remove(id string) error
	Dir(id string) string
	Working() bool
	Attaching() bool
	HoldAttach() (release func(), ok bool)
	// WHY: 読める結果が無ければ nil
	Report(id string) *videomake.Report
	Forget(id string) error
	// WHY: 作業フォルダの外を指す場所とリンクは、無い物として返す
	Video(id, path string) (string, videomake.File, bool)
}
