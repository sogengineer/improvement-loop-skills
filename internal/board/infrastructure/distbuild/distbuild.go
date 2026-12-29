//declscope:core

package distbuild

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

const keyChars = 16

// WHY: .dockerignore の許す一覧とずれると、画面を直しても古い組み立てを配り続ける
func inputs() []string {
	return []string{"Dockerfile", ".dockerignore", "index.html", "package.json", "pnpm-lock.yaml", "pnpm-workspace.yaml",
		"tsconfig.json", "vite.config.ts", "scripts/emit-licenses.ts", "src"}
}

type file struct {
	rel  string
	body []byte
}

// WHY: 一度に読んだ中身から名も写しも作る。読み直すと、間に変わった元が古い名で残る
func Screen(source, cache string, build func(from, to string) error) (string, error) {
	files, err := read(source)
	if err != nil {
		return "", err
	}
	done := filepath.Join(cache, key(files))
	if built(done) {
		return done, nil
	}
	if err := os.MkdirAll(cache, 0o700); err != nil {
		return "", message.Errorf("画面の置き場を作れない: %w", "Cannot create the screen cache: %w", err)
	}
	lock, err := oslock.Hold(filepath.Join(cache, "build.lock"))
	if err != nil {
		return "", err
	}
	defer func() {
		_ = lock.Close() // WHY: 閉じられなくても、プロセスが終われば OS がロックを外す
	}()
	if built(done) {
		return done, nil
	}
	return done, assemble(files, cache, done, build)
}

func built(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "index.html"))
	return err == nil
}

func read(source string) ([]file, error) {
	var files []file
	for _, name := range inputs() {
		err := filepath.WalkDir(filepath.Join(source, filepath.FromSlash(name)), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(source, path)
			files = append(files, file{rel: filepath.ToSlash(rel), body: body})
			return err
		})
		if err != nil {
			return nil, message.Errorf("画面の元を読めない: %w", "Cannot read the screen sources: %w", err)
		}
	}
	return files, nil
}

func key(files []file) string {
	sum := sha256.New()
	for _, f := range files {
		// WHY: 長さを挟まないと、中身に区切りの字を含む別の組が同じ名になる
		_, _ = fmt.Fprintf(sum, "%s\x00%d\x00%s\x00", f.rel, len(f.body), f.body) // WHY: ハッシュへの書き込みは誤りを返さない
	}
	return hex.EncodeToString(sum.Sum(nil))[:keyChars]
}

func assemble(files []file, cache, done string, build func(from, to string) error) error {
	work, err := os.MkdirTemp(cache, "build-")
	if err != nil {
		return message.Errorf("組み立ての場所を作れない: %w", "Cannot create the build folder: %w", err)
	}
	defer func() {
		_ = os.RemoveAll(work) // WHY: 残っても次の組み立ては別の名を使う
	}()
	from, to := filepath.Join(work, "source"), filepath.Join(work, "screen")
	for _, f := range files {
		path := filepath.Join(from, filepath.FromSlash(f.rel))
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, f.body, 0o600)); err != nil {
			return message.Errorf("画面の元を写せない: %w", "Cannot copy the screen sources: %w", err)
		}
	}
	if err := build(from, to); err != nil {
		return err
	}
	if !built(to) {
		return message.Errorf("組み立てた画面に index.html が無い", "The built screen has no index.html")
	}
	if err := os.Rename(to, done); err != nil {
		return message.Errorf("組み立てた画面を置けない: %w", "Cannot put the built screen in place: %w", err)
	}
	return nil
}
