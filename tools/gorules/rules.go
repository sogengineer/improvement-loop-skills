//declscope:core

package main

import (
	"fmt"
	"go/token"
)

type Violation struct {
	Path    string
	Line    int
	Rule    string
	Message string
}

func (v Violation) String() string {
	return fmt.Sprintf("%s:%d: [%s] %s", v.Path, v.Line, v.Rule, v.Message)
}

type CallPair struct {
	Port  string
	Begin string
	End   string
}

type Config struct {
	ClockPackages      []string
	RecordPorts        []string
	RecordPortPackages []string
	NolintBudget       map[string]map[string]int
	ReadPorts          []string
	CallPairs          []CallPair
	TechWords          []string
	TypeSuffixAllow    []string
	GoroutineLayers    []string
	Glossary           map[string]glossaryEntry
	AllowedDeps        map[string][]string
}

type Rule struct {
	ID    string
	Check func(*Program, Config) []Violation
}

//declscope:shared
const loadRule = "load"

// WHY: 画面と Python の側のコメントの検査は Go の構文と型を読めないので流用しない
var Rules = []Rule{
	{ID: "comment-why", Check: checkComments},
	{ID: "comment-no-refs", Check: checkCommentRefs},
	{ID: "layer-imports", Check: checkLayerImports},
	{ID: "port-placement", Check: checkPortPlacement},
	{ID: "error-wrap", Check: checkErrorWrap},
	{ID: "error-discard", Check: checkErrorDiscard},
	{ID: "clock", Check: checkClock},
	{ID: "record-exec", Check: checkRecordExec},
	{ID: "constructor-returns-port", Check: checkConstructorReturnsPort},
	{ID: "port-needs-substitute", Check: checkPortNeedsSubstitute},
	{ID: "one-fake-per-port", Check: checkOneFakePerPort},
	{ID: "port-tech-words", Check: checkPortTechWords},
	{ID: "read-port-no-writes", Check: checkReadPortNoWrites},
	{ID: "paired-call", Check: checkPairedCall},
	{ID: "goroutine-placement", Check: checkGoroutinePlacement},
	{ID: "errgroup-usage", Check: checkErrgroupUsage},
	{ID: "domain-construct-via-new", Check: checkDomainConstructViaNew},
	{ID: "domain-exported-fields", Check: checkDomainExportedFields},
	{ID: "dep-allowlist", Check: checkDepguardAllow},
	{ID: "glossary-names", Check: checkGlossaryNames},
	{ID: "generic-names", Check: checkGenericNames},
	{ID: "type-suffix", Check: checkTypeSuffix},
	{ID: "no-mutable-globals", Check: checkNoMutableGlobals},
	{ID: "unreachable-exported", Check: checkUnreachableExported},
	{ID: "close-deferred", Check: checkCloseDeferred},
	{ID: "location-error-discard", Check: checkLocationErrorDiscard},
	{ID: "hook-no-exec", Check: checkHookNoExec},
	{ID: "exec-wait-delay", Check: checkExecWaitDelay},
}

var Fixes = map[string]string{
	"comment-why":              "説明のコメントは消す（頭に WHY: を付けても直らない）。名前やテストの名前で分かることは書かない。残してよいのは、知らずに直すと壊れる理由だけ（`// WHY: <こうしないと何が起きるか>`、1行・100字まで）。指示（//nolint・//declscope: など）の違反は、かっこの中の形に直す",
	"comment-no-refs":          "コメントに文書の番号（決定・契約・設計書・受け入れの条件・指摘・PR・段階）を書かない。読む人はその文書を開けない。番号を消し、理由そのものを書く。書けなければコメントごと消す",
	"layer-imports":            "import の向きは domain→domain、application→domain・application、infrastructure→domain・application・infrastructure、interface→すべて。使う側に口を置き、外側が実装する",
	"port-placement":           "インターフェース（口）は使う側（application・domain）に宣言し、infrastructure には実装だけを置く。例: application に `type Store interface{ Save() error }`",
	"error-wrap":               "エラーは `fmt.Errorf(\"…: %w\", err)`（人に見せる所は、2つの文の両方に `%w` を書く `message.Errorf`）で包み、`errors.Is`・`errors.As` で比べる（`err != nil` は通す）",
	"error-discard":            "エラーを含む戻り値は受けて扱う。捨てるときは同じ行に理由を書く。例: `_ = f.Close() // WHY: <理由>`",
	"clock":                    "時刻は時計の口（ClockPackages の実装）から受け取る。`time.Local` と `(time.Time).Local` は使わず、場所を明示する",
	"record-exec":              "記録を書き換える処理（RecordPorts の口を呼ぶ関数と口の実装）の中で外のコマンドを起こさない。記録を書き終えた後、記録の外の関数で起こす。記録の口のパッケージ（RecordPortPackages）を作ったら、その口を RecordPorts に名指しする",
	"constructor-returns-port": "infrastructure の `New*` は application・domain の口（interface）の型を返し、実装の型は非公開にする。例: `func NewStore() app.Store { return &store{} }`",
	"port-needs-substitute":    "口には本番の実装とテストの替え玉の2つを置く。実装が1つでテストでも差し替えない口は作らず、具体の型を直に使う",
	"one-fake-per-port":        "替え玉は口ごとに1つにし、失敗させたい動きは欄で切り替える。テストのファイルごとに別の替え玉を書かない",
	"port-tech-words":          "口の名とメソッドの名に技術の語（SQL・DB・HTTP・JSON・File など）を入れない。保存は `Save`・`Append` のように業務の語で書く。`Insert` と `Update` は並べない",
	"read-port-no-writes":      "読みだけの口（ReadPorts）に `Save`・`Write`・`Append`・`Delete`・`Update`・`Put` などの書き込みのメソッドを置かず、書く口を別に作る",
	"paired-call":              "対の前側（CallPairs の Begin）を呼んだ関数の中で、後ろ側（End）を `defer` で呼ぶ",
	"domain-construct-via-new": "domain の外で domain の構造体を `domain.X{…}`・`new(domain.X)`・`var x domain.X`・`domain.X(v)`・名前つきの戻り値・配列・`make` で作らず、domain の `NewX(...)` から作る（約束は作る関数の中で確かめる）",
	"domain-exported-fields":   "domain の構造体の欄は非公開にし（公開の型の埋め込みも欄になる）、読むときはメソッドで返す（公開の欄は外から約束を破った値を作れる）",
	"dep-allowlist":            "使ってよい依存は .golangci.yml の depguard の allow の一覧だけ（apps/desktop は desktop の一覧、ほかは main の一覧。build の制約・OS 別・生成物・テストのファイルも同じ）。足すのは標準ライブラリと今の依存で書けないときだけで、末尾に `$`（その名だけ）か `/`（その下だけ）を付ける",
	"glossary-names":           "識別子（型・関数・変数・欄・range の変数・ラベル・import の別名・パッケージ名）と構造体のタグ（json・yaml）のキーは GLOSSARY.md の英語の名に従い、古い言い方の語は使わない（正本は tools/glossary/terms.json）",
	"errgroup-usage":           "errgroup の group は関数の中で `errgroup.WithContext` か `var g errgroup.Group` で作り、同じ関数で `Wait` を呼んでエラーを扱う。`Go`・`TryGo`・`SetLimit`・`Wait` の呼び出し以外には使わず（渡さない・返さない・欄・要素・引数に置かない）、`SetLimit` は定数の正の値で、繰り返しの中の `Go` の前に置く",
	"goroutine-placement":      "goroutine は errgroup の `Go`・`TryGo` からだけ起こし、素の `go` 文と `sync.WaitGroup` は使わない（テストも同じ）。errgroup を import してよいのは GoroutineLayers の層（infrastructure・interface）だけ",
	"generic-names":            "公開の関数の名は `Process`・`Handle`・`Do`・`Get`・`Fetch`・`Execute` だけにせず、対象を名に入れる。変数の名も `data`・`result`・`info`・`item`・`tmp` だけにしない",
	"type-suffix":              "型の名に `Data`・`Info`・`DTO`・`Model`・`Impl`・`Manager` を付けず、業務の名にする（例外は TypeSuffixAllow）",
	"no-mutable-globals":       "パッケージの変数を関数の中で書き換えない。状態は構造体に持たせて組み立てで渡す。番地を外へ出さず、表から引く関数は値か添字で返す",
	"unreachable-exported":     "公開の型・関数・定数・変数・フィールドは本番のコードから使う。テストからしか使わないものは消すか非公開にする",
	"close-deferred":           "`os.Open`・`os.Create`・`os.OpenFile` で開いた値は同じ関数の中で `defer f.Close()` などで閉じる（呼び出し元へ返すときは通す）",
	"location-error-discard":   "場所を返す関数（`os.MkdirTemp`・`os.CreateTemp`・`os.Getwd`・`os.UserHomeDir`・`filepath.Abs` など）の誤りは、理由があっても捨てない。誤りのときは空の名で進まず、返すか、その場所を使わない道へ分ける",
	"hook-no-exec":             "フック（internal/hooks の本番のコード）は os/exec を import せず、外のコマンドを起こさない。loopctl の手は Go の関数で直に呼び、呼び先の有無をコンパイルで決める",
	"exec-wait-delay":          "時間切れのある外のコマンドは internal/platform/infrastructure/bounded の Command（エンジン・道具。孫は呼んだ側の組に残す）か GroupCommand（ランナー。孫ごと止める）で起こす。使えない別のモジュールでは、exec.CommandContext の結果を変数に置き、同じ宣言の中で `<変数>.WaitDelay` を置き、同じファイルで終わりの `exec.ErrWaitDelay` を成功に読み替える（子が出力の管を孫に渡すと、Wait が孫の終わりまで待つ。WaitDelay を置くと、終了コード0の子でも孫が管を握れば ErrWaitDelay が返る）",
	loadRule:                   "Go の toolchain で型を決められる形に直す（外の依存は .golangci.yml の depguard の一覧にあるものだけ。lint は errgroup 以外の外の依存を空の代用品で読む）",
}

var AllowedImports = map[string][]string{
	"domain":         {"domain"},
	"application":    {"domain", "application"},
	"infrastructure": {"domain", "application", "infrastructure"},
	"interface":      {"domain", "application", "infrastructure", "interface", ""},
}

var ClockPackages = []string{"infrastructure/clock", "hookbench/clock"}

var RecordPorts = []string{"github.com/sogengineer/improvement-loop-skills/internal/record/application/record.RecordPort"}

// WHY: RecordPorts に寄せると口の型ができる前は名指しを求められないので、パッケージの場所は別に持つ
var RecordPortPackages = []string{"application/record"}

var NolintBudget = map[string]map[string]int{}

//declscope:shared
const selfModule = "improvement-loop-skills/tools/gorules"

var ReadPorts = []string{"github.com/sogengineer/improvement-loop-skills/internal/record/application/record.RecordReader"}

var CallPairs = []CallPair{}

var TechWords = []string{"sql", "db", "database", "http", "json", "file", "redis", "postgres", "mysql", "sqlite", "s3", "sftp", "grpc"}

var TypeSuffixAllow = []string{}

var GoroutineLayers = []string{"infrastructure", "interface", ""}

func DefaultConfig() Config {
	return Config{
		ClockPackages: ClockPackages, RecordPorts: RecordPorts, RecordPortPackages: RecordPortPackages, NolintBudget: NolintBudget,
		ReadPorts: ReadPorts, CallPairs: CallPairs, TechWords: TechWords, TypeSuffixAllow: TypeSuffixAllow, GoroutineLayers: GoroutineLayers,
	}
}

//declscope:shared
func fixOf(id string) string {
	return Fixes[id]
}

//declscope:shared
func (p *Program) report(f *SourceFile, pos token.Pos, id, detail string) Violation {
	return Violation{Path: f.Path, Line: p.Fset.Position(pos).Line, Rule: id, Message: detail + "。" + fixOf(id)}
}
