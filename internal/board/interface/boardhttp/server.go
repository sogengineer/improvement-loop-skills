//declscope:core

package boardhttp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/pullflow"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/makework"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type Server struct {
	Loops  func() []boardview.LoopSource
	Screen string
	GitHub boardview.PullReader
	Run    func(args ...string) int
	Open   func(url string) error
	// WHY: nil の起動（ブラウザ版）では、GitHub と設定へ書く口を開けない
	Flow       *pullflow.Flow
	SetApprove func(repo, mode string) error
	// WHY: nil の起動（ブラウザ版）では、動画の口を開けない
	Video     *pullflow.VideoFlow
	PickVideo func() (string, error)
	// WHY: アプリは環境を重ねた後でないと状態の場所と loopctl が決まらないので、要求のたびに作る
	Studio func() (*makework.Studio, error)
	Now    func() domain.Instant
	Log    io.Writer
	// WHY: 出力に書く知らせの言語。空なら日本語
	Language message.Language
	mu       sync.Mutex
	kept     map[string]*keptLoop
	merges   chan struct{}
	videos   chan func(context.Context)
	picks    map[string]videoTarget
	heard    sync.Map
}

type keptLoop struct {
	resuming sync.Mutex
	talking  sync.Mutex
	view     boardview.Reused
}

func (s *Server) of(key string) *keptLoop {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.kept == nil {
		s.kept = map[string]*keptLoop{}
	}
	if s.kept[key] == nil {
		s.kept[key] = &keptLoop{}
	}
	return s.kept[key]
}

func (s *Server) view(l boardview.LoopSource, language message.Language) (*boardview.View, error) {
	snap, err := l.Read()
	if err != nil {
		return nil, err
	}
	snap.Language = language
	return s.of(l.Loop.Key).view.View(snap, s.Now()), nil
}

func (s *Server) Board() boardview.Board { return s.BoardIn(message.Japanese) }

func (s *Server) BoardIn(language message.Language) boardview.Board {
	out := boardview.Board{Schema: boardview.Schema, Now: int64(s.Now()), Loops: []boardview.Loop{}}
	for _, l := range s.Loops() {
		loop := l.Loop
		loop.View, _ = s.view(l, language) // WHY: 読めない理由は集める側が出力に書く。画面には view の無いループとして並ぶ
		out.Loops = append(out.Loops, loop)
	}
	return out
}

func (s *Server) Serve(ctx context.Context, ln net.Listener, names ...TailnetName) error {
	at, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return message.Errorf("待ち受けの番号を引けない", "Cannot resolve the listening port")
	}
	access := local(at.Port)
	access.Names = names
	handler, err := s.Handler(access)
	if err != nil {
		return err
	}
	web := s.web(handler)
	both, ending := errgroup.WithContext(ctx)
	both.Go(func() error {
		<-ending.Done()
		return web.Close()
	})
	both.Go(func() error {
		if err := web.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			return message.Errorf("配るのを続けられない: %w", "Cannot keep serving: %w", err)
		}
		return nil
	})
	return both.Wait()
}

// WHY: アプリは待ち受けずに窓から直に呼ぶので、守りごと渡す。素の口を出すと守りを外して使える
func (s *Server) Handler(a Access) (http.Handler, error) {
	g, err := newGuard(a)
	if err != nil {
		return nil, err
	}
	return s.handler(g), nil
}

// WHY: 読む時間の上限が無いと、送りかけの要求が接続を握り続ける
func (s *Server) web(h http.Handler) *http.Server {
	return &http.Server{Handler: h, ReadTimeout: readLimit}
}

func (s *Server) handler(g guard) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		guardHeaders(w.Header())
		if code := s.refusal(g, r); code != 0 {
			s.reply(w, code, refused)
			return
		}
		allow, write := []string{http.MethodGet, http.MethodHead}, false
		if slices.Contains(s.posts(), r.URL.Path) {
			allow, write = []string{http.MethodPost}, true
		}
		if !slices.Contains(allow, r.Method) {
			w.Header().Set("Allow", strings.Join(allow, ", "))
			s.reply(w, http.StatusMethodNotAllowed, refused)
			return
		}
		switch path := r.URL.Path; {
		case write:
			code, value := s.write(r, g)
			s.json(w, code, value)
		case path == "/board.json":
			s.json(w, http.StatusOK, s.BoardIn(languageOf(r)))
		case path == "/pulls.json":
			s.json(w, http.StatusOK, s.pulls())
		case path == themePath || path == themePullsPath || path == conflictPath:
			code, value := s.aboutTheme(r)
			s.json(w, code, value)
		case s.Video != nil && (path == videoStatusPath || path == videoFilePath):
			s.videoRead(w, r)
		case s.Studio != nil && slices.Contains(makeReads, path):
			s.makeRead(w, r, g)
		case path == "/" || path == "/index.html":
			s.index(w, g)
		default:
			s.file(w, r)
		}
	}
}

func (s *Server) posts() []string {
	posts := []string{answerPath, instructPath, restartPath, steerPath, requestPath, talkPath}
	if s.Open != nil {
		posts = append(posts, openPath)
	}
	if s.Flow != nil {
		posts = append(posts, pullPath, mergePath, settingsPath)
	}
	if s.Video != nil {
		posts = append(posts, videoPath)
	}
	if s.Studio != nil {
		posts = append(posts, makePath)
	}
	return posts
}

// WHY: レーンの名はループをまたいで重なる。合う key が無いときに1つ目へ送ると、別のループに答えが入る
func (s *Server) loopOf(key string) (boardview.LoopSource, bool) {
	list := s.Loops()
	i := slices.IndexFunc(list, func(l boardview.LoopSource) bool { return l.Loop.Key == key })
	if i < 0 {
		return boardview.LoopSource{}, false
	}
	return list[i], true
}

// WHY: 要求1つを読む口は、断り方をここでそろえる。口ごとに書くと、無い要求と読めない記録の見分けがずれる
func (s *Server) aboutTheme(r *http.Request) (int, any) {
	path, lane := r.URL.Path, r.URL.Query().Get("lane")
	loop, ok := s.loopOf(r.URL.Query().Get("loop"))
	if !ok {
		return http.StatusNotFound, said(refused)
	}
	snap, err := loop.Read()
	if err != nil {
		return http.StatusServiceUnavailable, said(failed)
	}
	now := s.Now()
	snap.Language = languageOf(r)
	if path == themePath {
		detail, ok := boardview.Detail(snap, now, lane, loop.Subjects)
		if !ok {
			return http.StatusNotFound, said(refused)
		}
		return http.StatusOK, detail
	}
	view := s.of(loop.Loop.Key).view.View(snap, now)
	themes := append(slices.Clone(view.Themes), view.Past...)
	at := slices.IndexFunc(themes, func(t boardview.Theme) bool { return t.Lane == lane })
	switch {
	case at < 0:
		return http.StatusNotFound, said(refused)
	case path == conflictPath:
		return http.StatusOK, s.themeConflicts(loop, themes[at], snap.Language)
	}
	return http.StatusOK, s.themePulls(loop.Loop.Repo.ID, themes[at])
}

func (s *Server) write(r *http.Request, g guard) (int, any) {
	if code := g.refuseWrite(r); code != 0 {
		return code, said(refused)
	}
	body, code := readBody(r)
	if code != 0 {
		return code, said(refused)
	}
	path, key := r.URL.Path, r.URL.Query().Get("loop")
	switch path {
	case openPath, pullPath, mergePath, settingsPath:
		code, word := s.change(path, key, body)
		return code, said(word)
	case makePath:
		return s.makeWrite(r.Context(), key, body, languageOf(r))
	}
	loop, ok := s.loopOf(key)
	if !ok {
		return http.StatusNotFound, said(refused)
	}
	switch path {
	case talkPath:
		return s.talk(r.Context(), loop, body, languageOf(r))
	case videoPath:
		return s.video(loop, body, languageOf(r))
	}
	code, word := s.send(path, loop, body)
	return code, said(word)
}

func (s *Server) index(w http.ResponseWriter, g guard) {
	page, err := os.ReadFile(filepath.Join(s.Screen, "index.html"))
	if err != nil {
		s.sayError(err)
		s.reply(w, http.StatusNotFound, failed)
		return
	}
	meta := `<meta name="loop-board-answer" content="` + g.token + `">`
	if g.access.Embedded {
		meta += `<meta name="loop-board-host" content="app">`
		// WHY: 受けた字をそのまま入れると、ページに任意の字を書き込める
		language := message.Japanese
		if g.access.Language == message.English {
			language = message.English
		}
		meta += `<meta name="loop-board-language" content="` + string(language) + `">`
	}
	meta += `</head>`
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	s.body(w, http.StatusOK, bytes.Replace(page, []byte("</head>"), []byte(meta), 1))
}

// WHY: リンクをたどった先で確かめないと、組み立てた物の外のファイルを配れる
func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	root, rootErr := filepath.EvalSymlinks(s.Screen)
	path, err := filepath.EvalSymlinks(filepath.Join(s.Screen, filepath.FromSlash(r.URL.Path)))
	if rootErr != nil || err != nil || !strings.HasPrefix(path, root+string(filepath.Separator)) {
		s.reply(w, http.StatusNotFound, refused)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		s.reply(w, http.StatusNotFound, refused)
		return
	}
	defer func() {
		_ = f.Close() // WHY: 読むだけのファイル。閉じる誤りで失う物は無い
	}()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		s.reply(w, http.StatusNotFound, refused)
		return
	}
	http.ServeContent(w, r, path, info.ModTime(), f)
}

func said(word string) map[string]string { return map[string]string{"result": word} }

func (s *Server) reply(w http.ResponseWriter, code int, word string) { s.json(w, code, said(word)) }

func (s *Server) json(w http.ResponseWriter, code int, value any) {
	raw, err := json.Marshal(value)
	if err != nil {
		s.sayError(err)
		code, raw = http.StatusInternalServerError, nil
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	s.body(w, code, raw)
}

func (s *Server) body(w http.ResponseWriter, code int, raw []byte) {
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_, _ = w.Write(raw) // WHY: 相手が先に閉じただけで、直せる物が無い
}

func (s *Server) sayError(err error) {
	_, _ = fmt.Fprintln(s.Log, message.FromError(err).In(s.Language)) // WHY: 書けないときは知らせる先が無い
}

// WHY: 知らない値と無いときを日本語にしないと、言語を渡さない読み手の字が替わる
func languageOf(r *http.Request) message.Language {
	if l, ok := message.NewLanguage(r.URL.Query().Get("lang")); ok {
		return l
	}
	return message.Japanese
}
