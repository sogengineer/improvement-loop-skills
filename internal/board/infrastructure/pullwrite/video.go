//declscope:core

package pullwrite

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/pullflow"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

const (
	videoLimit    = 10 * time.Minute
	videoStartLen = 12
	videoBodyFile = "body.md"
	boxTypeAt     = 4
	boxTypeEnd    = 8
	boxHead       = 8
	boxLongHead   = 16
)

// WHY: New の口に足すと、動画を使わないマージの替え玉まで全部のメソッドが要る
func NewVideo(read *source.GitHub, log io.Writer, said ...message.Language) pullflow.VideoGitHub {
	g := &writer{read: read, log: log}
	if len(said) > 0 {
		g.said = said[0]
	}
	return g
}

func (g *writer) PullBody(repo string, number int) (pulls.VideoBody, bool) {
	return g.read.PullBody(repo, number)
}

// WHY: --attach の無い gh に渡すと、知らない旗として落ちる
func (g *writer) CanAttach() bool {
	ctx, cancel := context.WithTimeout(context.Background(), askLimit)
	defer cancel()
	help, err := run(ctx, nil, "gh", "pr", "edit", "--help")
	if err != nil {
		g.say(err)
	}
	return bytes.Contains(help, []byte("--attach"))
}

func (g *writer) WriteBody(repo string, number int, body string) error {
	if number <= 0 || !source.ValidRepo(repo) {
		return errArgument
	}
	ctx, cancel := context.WithTimeout(context.Background(), mergeLimit)
	defer cancel()
	_, err := run(ctx, []byte(body), "gh", "pr", "edit", strconv.Itoa(number), "-R", repo, "--body-file", "-")
	return g.heard(err)
}

func (g *writer) Attach(repo string, number int, body, file string) error {
	return g.attach(videoLimit, repo, number, body, file)
}

// WHY: run は作業の場所を選べない。本文の ![](名) と --attach を同じ名で渡すため、写しの場所で起こす
func (g *writer) attach(limit time.Duration, repo string, number int, body, file string) error {
	if number <= 0 || !source.ValidRepo(repo) {
		return errArgument
	}
	dir := filepath.Dir(file)
	if err := os.WriteFile(filepath.Join(dir, videoBodyFile), []byte(body), 0o600); err != nil {
		return g.heard(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := bounded.Command(ctx, "gh", "pr", "edit", strconv.Itoa(number), "-R", repo, "--body-file", videoBodyFile, "--attach", filepath.Base(file))
	var errOut bytes.Buffer
	cmd.Dir, cmd.Env, cmd.Stderr = dir, append(os.Environ(), "GH_DEBUG="), &errOut
	err := cmd.Run()
	if err != nil {
		said := strings.Join(strings.Fields(errOut.String()), " ")
		err = commandError{message.Errorf("gh pr edit が落ちた: %w: %s", "gh pr edit failed: %w: %s", err, said), said}
	}
	return g.heard(err)
}

// WHY: 画面へ返すのは gh の断りの字だけにする。引数には手元の道が載る
func (g *writer) heard(err error) error {
	if err == nil {
		return nil
	}
	g.say(err)
	var gh commandError
	if errors.As(err, &gh) {
		return errors.New(gh.said)
	}
	return err
}

type videoFiles struct{}

func NewVideoFiles() pullflow.VideoFiles { return videoFiles{} }

func (videoFiles) Inspect(path string) (int64, []byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = f.Close() }() // WHY: 読むだけなので閉じる失敗は結果を変えない
	info, err := f.Stat()
	if err != nil {
		return 0, nil, err
	}
	if !info.Mode().IsRegular() {
		return 0, nil, errArgument
	}
	start := make([]byte, videoStartLen)
	n, err := f.Read(start)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, nil, err
	}
	return info.Size(), start[:n], nil
}

func (videoFiles) Whole(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }() // WHY: 読むだけなので閉じる失敗は結果を変えない
	info, err := f.Stat()
	return err == nil && wholeMP4(info.Size(), f)
}

// WHY: 先頭の形だけでは途中で切れたファイルも通るので、箱が末尾まで揃い moov があるかを見る
func wholeMP4(size int64, file io.ReaderAt) bool {
	moov := false
	head := make([]byte, boxLongHead)
	for at := int64(0); at < size; {
		read, _ := file.ReadAt(head, at) // WHY: 末尾の短い読みは誤りになるので、読めた長さで決める
		if read < boxHead {
			return false
		}
		length, least := int64(binary.BigEndian.Uint32(head)), int64(boxHead)
		switch {
		case length == 0:
			length = size - at
		case length == 1 && read == boxLongHead:
			length, least = int64(binary.BigEndian.Uint64(head[boxHead:])&math.MaxInt64), boxLongHead
		}
		if length < least || length > size-at {
			return false
		}
		moov = moov || string(head[boxTypeAt:boxTypeEnd]) == "moov"
		at += length
	}
	return moov
}

// WHY: 元の名は使わない。上げた物の名から、手元のファイルの名が見える
func (videoFiles) Copy(path string) (string, error) {
	from, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = from.Close() }() // WHY: 読むだけなので閉じる失敗は結果を変えない
	dir, err := os.MkdirTemp("", "loop-video-*")
	if err != nil {
		return "", err
	}
	to, err := os.CreateTemp(dir, "video-*.mp4")
	if err != nil {
		return "", errors.Join(err, os.RemoveAll(dir))
	}
	_, err = io.Copy(to, from)
	if err = errors.Join(err, to.Close()); err != nil {
		return "", errors.Join(err, os.RemoveAll(dir))
	}
	return to.Name(), nil
}

func (videoFiles) Drop(file string) {
	_ = os.RemoveAll(filepath.Dir(file)) // WHY: 消せなくても一時の場所なので、後で OS が消す
}
