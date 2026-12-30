package launchd

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const labelHashChars = 12

// WHY: ループごとに1つのジョブにする。設定の場所から名を作るので、同じループを2度入れても同じ名で置き換わる
func Label(config string) string {
	sum := sha256.Sum256([]byte(config))
	return "improvement-loop.runner." + hex.EncodeToString(sum[:])[:labelHashChars]
}

// WHY: Program に版つきの場所を登録すると、版を上げた後も古い実行ファイルが起こされる
type Spec struct {
	Label   string
	Program string
	Args    []string
	LogPath string
	Env     map[string]string
}

// WHY: 落ちた（0 でない終わり）ときだけ起こし直す。止めた後に閉じ終えたランナーは 0 で終わり、起こし直さない。版の上げの切れ目は 0 でない終わりで起こし直してもらう
func Plist(s Spec) []byte {
	lines := []string{
		`<?xml version="1.0" encoding="UTF-8"?>`,
		`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">`,
		`<plist version="1.0">`, "<dict>",
	}
	key := func(k, value string) {
		lines = append(lines, "\t<key>"+launchdEscape(k)+"</key>", "\t"+value)
	}
	key("Label", launchdString(s.Label))
	args := make([]string, 0, len(s.Args)+3)
	args = append(args, "<array>")
	for _, a := range append([]string{s.Program}, s.Args...) {
		args = append(args, "\t\t"+launchdString(a))
	}
	key("ProgramArguments", strings.Join(append(args, "\t</array>"), "\n"))
	key("RunAtLoad", "<true/>")
	key("KeepAlive", "<dict>\n\t\t<key>SuccessfulExit</key>\n\t\t<false/>\n\t</dict>")
	key("ProcessType", launchdString("Background"))
	key("StandardOutPath", launchdString(s.LogPath))
	key("StandardErrorPath", launchdString(s.LogPath))
	if len(s.Env) > 0 {
		names := make([]string, 0, len(s.Env))
		for name := range s.Env {
			names = append(names, name)
		}
		sort.Strings(names)
		env := make([]string, 0, 2*len(names)+2)
		env = append(env, "<dict>")
		for _, name := range names {
			env = append(env, "\t\t<key>"+launchdEscape(name)+"</key>", "\t\t"+launchdString(s.Env[name]))
		}
		key("EnvironmentVariables", strings.Join(append(env, "\t</dict>"), "\n"))
	}
	return []byte(strings.Join(append(lines, "</dict>", "</plist>"), "\n") + "\n")
}

func launchdString(s string) string {
	return "<string>" + launchdEscape(s) + "</string>"
}

func launchdEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s)) // WHY: strings.Builder への書き込みは誤りを返さない
	return b.String()
}

type Service struct {
	dir       string
	launchctl string
	domain    string
}

func NewService(dir, launchctl string, uid int) Service {
	return Service{dir: dir, launchctl: launchctl, domain: fmt.Sprintf("gui/%d", uid)}
}

func (s Service) path(label string) string {
	return filepath.Join(s.dir, label+".plist")
}

// WHY: 同じ名のジョブが入っていれば外してから、plist を置いて入れる（入れ直しで設定の変化が効く）
func (s Service) Install(spec Spec) (string, error) {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return "", message.Errorf("LaunchAgents のフォルダを作れない: %w", "Cannot create the LaunchAgents folder: %w", err)
	}
	path := s.path(spec.Label)
	_ = s.run("bootout", s.domain+"/"+spec.Label) // WHY: 入っていなければ断られる。入っていた物を外せたかは、次の bootstrap の成否で分かる
	if err := os.WriteFile(path, Plist(spec), 0o644); err != nil {
		return "", message.Errorf("plist を書けない: %w", "Cannot write the plist: %w", err)
	}
	if err := s.run("bootstrap", s.domain, path); err != nil {
		return path, err
	}
	return path, nil
}

func (s Service) Uninstall(label string) error {
	stopErr := s.run("bootout", s.domain+"/"+label)
	if err := os.Remove(s.path(label)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return message.Errorf("plist を消せない: %w", "Cannot remove the plist: %w", err)
	}
	if stopErr != nil {
		return message.Errorf("ジョブを外せなかったかもしれない（入っていなければ気にしなくてよい）: %w",
			"The job may not have been removed (ignore this if it was not installed): %w", stopErr)
	}
	return nil
}

func (s Service) Registered(label string) bool {
	return s.run("print", s.domain+"/"+label) == nil
}

// WHY: -k を付けると、動いているランナーを止めて起こし直す
func (s Service) Kick(label string) error {
	return s.run("kickstart", s.domain+"/"+label)
}

func (s Service) run(args ...string) error {
	out, err := exec.Command(s.launchctl, args...).CombinedOutput()
	if err != nil {
		return message.Errorf("launchctl %s が断った: %s: %w", "launchctl %s refused: %s: %w", strings.Join(args, " "), strings.TrimSpace(string(out)), err)
	}
	return nil
}
