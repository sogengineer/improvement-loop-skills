//declscope:core

package makework

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/makeflow"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/videomake"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/userstate"
)

const (
	stateName   = "state.json"
	gateLock    = "gate.lock"
	workLock    = "work.lock"
	attachLock  = "attach.lock"
	jobsDir     = "jobs"
	orderName   = "order.json"
	reportName  = "film/result.json"
	ownerOnly   = 0o700
	stateSchema = 1
)

type store struct{ dir string }

func NewStore() (makeflow.Store, error) {
	base, err := userstate.Dir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(base, "video")
	if err := os.MkdirAll(filepath.Join(dir, jobsDir), ownerOnly); err != nil {
		return nil, message.Errorf("動画のフォルダ全体を作れない: %w", "cannot create the video folder: %w", err)
	}
	return store{dir: dir}, nil
}

func unlocker(lock *os.File) func() {
	return func() {
		_ = lock.Close() // WHY: 閉じられなくても、プロセスが終われば OS がロックを外す
	}
}

func (s store) Gate() (func(), error) {
	lock, err := oslock.Hold(filepath.Join(s.dir, gateLock))
	if err != nil {
		return nil, err
	}
	return unlocker(lock), nil
}

func (s store) Working() bool { return oslock.Held(filepath.Join(s.dir, workLock)) }

func (s store) Attaching() bool { return oslock.Held(filepath.Join(s.dir, attachLock)) }

func (s store) HoldAttach() (func(), bool) {
	lock, err := oslock.TryLock(filepath.Join(s.dir, attachLock))
	if err != nil {
		return nil, false
	}
	return unlocker(lock), true
}

type pullWire struct {
	Loop   string `json:"loop"`
	Repo   string `json:"repo"`
	Number int    `json:"number"`
}

type failureWire struct {
	Kind      videomake.Kind `json:"kind"`
	Field     string         `json:"field"`
	Message   string         `json:"message"`
	Resumable bool           `json:"resumable"`
}

type jobWire struct {
	ID      string          `json:"id"`
	Sha     string          `json:"sha,omitempty"`
	Head    string          `json:"head,omitempty"`
	Pull    pullWire        `json:"pull"`
	Order   json.RawMessage `json:"order"`
	Failure *failureWire    `json:"failure,omitempty"`
	Path    string          `json:"path,omitempty"`
	Video   string          `json:"video,omitempty"`
	Notes   json.RawMessage `json:"notes,omitempty"`
}

type stateWire struct {
	Schema int      `json:"schema"`
	Made   *jobWire `json:"made"`
	Next   *jobWire `json:"next"`
	Last   *jobWire `json:"order"`
}

func wireOf(job videomake.Job, has bool) *jobWire {
	if !has {
		return nil
	}
	t := job.Target()
	wire := &jobWire{
		ID: job.ID(), Sha: job.Sha(), Head: job.Head(), Pull: pullWire{t.Loop(), t.Repo(), t.Number()},
		Order: job.Order().Raw(), Path: job.Path(), Video: job.Video(), Notes: job.Notes(),
	}
	if f := job.Failure(); f != nil {
		wire.Failure = &failureWire{f.Kind(), f.Field(), f.Message(), f.Resumable()}
	}
	return wire
}

func (w *jobWire) job() (*videomake.Job, error) {
	if w == nil {
		return nil, nil
	}
	order, err := ParseOrder(w.Order)
	if err != nil {
		return nil, err
	}
	job := videomake.NewJob(w.ID, videomake.NewTarget(w.Pull.Loop, w.Pull.Repo, w.Pull.Number), order).
		Sealed(w.Sha).Headed(w.Head).Filmed(w.Path, w.Video, w.Notes)
	if f := w.Failure; f != nil {
		failure := videomake.NewFailure(f.Kind, f.Field, f.Message, f.Resumable)
		job = job.Failed(&failure)
	}
	return &job, nil
}

func (s store) Load() (videomake.State, error) {
	none := videomake.NewState(nil, nil, nil)
	raw, err := os.ReadFile(filepath.Join(s.dir, stateName))
	if errors.Is(err, fs.ErrNotExist) {
		return none, nil
	}
	wire := stateWire{}
	if err == nil {
		err = json.Unmarshal(raw, &wire)
	}
	// WHY: 知らない版を読んで書き戻すと、新しい版が控えた欄を消す
	if err == nil && wire.Schema != stateSchema {
		err = message.Errorf("版 %d は読めない", "cannot read version %d", wire.Schema)
	}
	var jobs [3]*videomake.Job
	for i, one := range []*jobWire{wire.Made, wire.Next, wire.Last} {
		if err == nil {
			jobs[i], err = one.job()
		}
	}
	if err != nil {
		return none, message.Errorf("動画の状態を読めない: %w", "cannot read the video state: %w", err)
	}
	return videomake.NewState(jobs[0], jobs[1], jobs[2]), nil
}

func (s store) Save(state videomake.State) error {
	raw, err := json.Marshal(stateWire{Schema: stateSchema, Made: wireOf(state.Made()), Next: wireOf(state.Next()), Last: wireOf(state.Last())})
	if err != nil {
		return message.Errorf("動画の状態を組み立てられない: %w", "cannot assemble the video state: %w", err)
	}
	return source.ReplaceFile(filepath.Join(s.dir, stateName), raw)
}

func (s store) Dir(id string) string { return filepath.Join(s.dir, jobsDir, id) }

func (s store) Open(id string, order videomake.Order) (string, error) {
	dir := s.Dir(id)
	for _, sub := range []string{"material", "tmp"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), ownerOnly); err != nil {
			return "", message.Errorf("動画のフォルダを作れない: %w", "cannot create the video job folder: %w", err)
		}
	}
	raw, err := ticket(id, filepath.Join(dir, "material"), order)
	if err != nil {
		return "", message.Errorf("動画の注文を組み立てられない: %w", "cannot assemble the video order: %w", err)
	}
	if err := source.ReplaceFile(filepath.Join(dir, orderName), raw); err != nil {
		return "", err
	}
	return digest(raw), nil
}

// WHY: 注文の欄は wakarium の形のまま持つので、作業の欄を足すだけで渡せる
func ticket(id, material string, order videomake.Order) ([]byte, error) {
	fields := map[string]any{}
	if err := json.Unmarshal(order.Raw(), &fields); err != nil {
		return nil, err
	}
	fields["version"], fields["kind"], fields["order_id"], fields["material_dir"], fields["max_bytes"] = 1, "new", id, material, videomake.MaxBytes
	return json.Marshal(fields)
}

func digest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (s store) Jobs() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.dir, jobsDir))
	if err != nil {
		return nil, message.Errorf("動画のフォルダ全体を読めない: %w", "cannot read the video folder: %w", err)
	}
	var ids []string
	for _, entry := range entries {
		ids = append(ids, entry.Name())
	}
	return ids, nil
}

// WHY: 空や上へ出る番号を消すと、全部の動画が消える
func (s store) Remove(id string) error {
	if !filepath.IsLocal(id) || filepath.Base(id) != id || id == "." {
		return message.Errorf("動画の番号でない: %q", "not a video id: %q", id)
	}
	if err := os.RemoveAll(s.Dir(id)); err != nil {
		return message.Errorf("動画のフォルダを消せない: %w", "cannot remove the video job folder: %w", err)
	}
	return nil
}

// WHY: リンクの先まで見ないと、作る側が置いたリンクで外のファイルを読む
func (s store) inside(id, path string) (string, bool) {
	root, err := filepath.EvalSymlinks(s.Dir(id))
	if err != nil {
		return "", false
	}
	full, err := filepath.EvalSymlinks(filepath.Join(s.Dir(id), path))
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(root, full)
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	info, err := os.Stat(full)
	return full, err == nil && info.Mode().IsRegular()
}

func (s store) Report(id string) *videomake.Report {
	path, ok := s.inside(id, reportName)
	if !ok {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return parseReport(raw)
}

func (s store) Forget(id string) error {
	if err := os.Remove(filepath.Join(s.Dir(id), reportName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return message.Errorf("前の結果を消せない: %w", "cannot remove the previous result: %w", err)
	}
	return nil
}

// WHY: 結果の場所は wakarium の作業フォルダ（film）からの相対
func (s store) Video(id, path string) (string, videomake.File, bool) {
	none := videomake.NewFile(0, "")
	if !filepath.IsLocal(path) {
		return "", none, false
	}
	full, ok := s.inside(id, filepath.Join("film", path))
	if !ok {
		return "", none, false
	}
	f, err := os.Open(full)
	if err != nil {
		return "", none, false
	}
	defer func() {
		_ = f.Close() // WHY: 読むだけで開いた
	}()
	sum := sha256.New()
	size, err := io.Copy(sum, f)
	if err != nil {
		return "", none, false
	}
	return full, videomake.NewFile(size, hex.EncodeToString(sum.Sum(nil))), true
}

type voiceWire struct {
	Speaker string `json:"speaker"`
	Name    string `json:"name"`
}

// WHY: この形は画面・状態のファイル・wakarium の注文で同じにする。別々に書くと欄が落ちる
type orderWire struct {
	Audience struct {
		Who   *string  `json:"who"`
		Knows []string `json:"knows"`
	} `json:"audience"`
	Message *string `json:"message"`
	Include []struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	} `json:"include"`
	Avoid   []string   `json:"avoid"`
	Title   *string    `json:"title"`
	Voice   *voiceWire `json:"voice"`
	Speed   *float64   `json:"speed"`
	Example *string    `json:"example"`
	Note    *string    `json:"note"`
}

func deref[T any](p *T) (value T) {
	if p != nil {
		value = *p
	}
	return value
}

func noOrder() videomake.Order { return videomake.NewOrder(nil, "", "", "", 0, nil) }

// WHY: 知らない欄を通すと、場所やコマンドを画面から渡す欄が後で黙って効きうる
func ParseOrder(raw []byte) (videomake.Order, error) {
	wire := orderWire{}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&wire)
	// WHY: 空の字と0は「おまかせ」と同じになるので、値としては受けない
	blank := wire.Title != nil && *wire.Title == "" || wire.Speed != nil && *wire.Speed <= 0 ||
		wire.Voice != nil && (wire.Voice.Speaker == "" || wire.Voice.Name == "")
	if err == nil && blank {
		err = message.Errorf("題・声・速さが空", "the title, voice or speed is empty")
	}
	if err != nil {
		return noOrder(), message.Errorf("注文を読めない: %w", "cannot read the order: %w", err)
	}
	title, voice, speed := deref(wire.Title), deref(wire.Voice), deref(wire.Speed)
	fields := []string{"audience.who", "audience.knows", "message", "include", "example"}
	null := []bool{wire.Audience.Who == nil, wire.Audience.Knows == nil, wire.Message == nil, wire.Include == nil, wire.Example == nil}
	var open []string
	for i, field := range fields {
		if null[i] {
			open = append(open, field)
		}
	}
	whole, err := json.Marshal(wire)
	if err != nil {
		return noOrder(), message.Errorf("注文を組み立てられない: %w", "cannot assemble the order: %w", err)
	}
	return videomake.NewOrder(whole, title, voice.Speaker, voice.Name, speed, open), nil
}

// WHY: 読めない結果は nil。理由の無い「できた」も「失敗」も作らない
func parseReport(raw []byte) *videomake.Report {
	var wire struct {
		OrderID  string `json:"order_id"`
		OrderSha string `json:"order_sha"`
		Outcome  string `json:"outcome"`
		Video    struct{ Path, Sha256 string }
		Used     struct {
			Title string    `json:"title"`
			Voice voiceWire `json:"voice"`
			Speed float64   `json:"speed"`
		} `json:"used"`
		Decisions   json.RawMessage `json:"decisions"`
		Differences json.RawMessage `json:"differences"`
		Scenes      json.RawMessage `json:"scenes"`
		Unchecked   json.RawMessage `json:"unchecked"`
		Error       *failureWire    `json:"error"`
	}
	var decisions []struct{ Field, Value, Why string }
	if json.Unmarshal(raw, &wire) != nil || len(wire.Decisions) > 0 && json.Unmarshal(wire.Decisions, &decisions) != nil {
		return nil
	}
	notes, err := json.Marshal(map[string]json.RawMessage{
		"decisions": wire.Decisions, "differences": wire.Differences, "scenes": wire.Scenes, "unchecked": wire.Unchecked,
	})
	if err != nil {
		return nil
	}
	var decided []string
	for _, one := range decisions {
		if one.Value != "" && one.Why != "" {
			decided = append(decided, one.Field)
		}
	}
	used := videomake.NewOrder(nil, wire.Used.Title, wire.Used.Voice.Speaker, wire.Used.Voice.Name, wire.Used.Speed, nil)
	claim := videomake.NewJob(wire.OrderID, videomake.NewTarget("", "", 0), used).Sealed(wire.OrderSha).Filmed(wire.Video.Path, wire.Video.Sha256, notes)
	if e := wire.Error; e != nil {
		failure := videomake.NewFailure(e.Kind, e.Field, e.Message, e.Resumable)
		claim = claim.Failed(&failure)
	}
	report := videomake.NewReport(wire.Outcome, claim, decided)
	return &report
}
