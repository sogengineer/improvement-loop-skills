//declscope:core

package makework

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

const (
	// WHY: 作業の間、守りが接続を断っている番号の控え。画面の口はこの番号でだけ開ける
	shutName = "shut.ports"
	// WHY: 後から開き直す画面の口のために、既定の番号はいつも断る。boardcli の既定と同じにする
	BoardPort = 8777
)

// WHY: 守りは相手の機械を選べず番号だけで断るので、外の API と名前引きの番号は断れない
var outsidePorts = []int{53, 80, 443}

// WHY: 声のエンジンと代理の口を断つと、エージェントが動けない
func (s *Studio) neededPorts() []int {
	ports := slices.Clone(outsidePorts)
	for _, address := range []string{s.engineURL, os.Getenv("HTTP_PROXY"), os.Getenv("HTTPS_PROXY")} {
		if u, err := url.Parse(address); err == nil {
			if port, err := strconv.Atoi(u.Port()); err == nil {
				ports = append(ports, port)
			}
		}
	}
	return ports
}

func listeningPorts(ctx context.Context) ([]int, error) {
	lsof, err := exec.LookPath("lsof")
	if err != nil {
		lsof = lsofPath
	}
	ctx, cancel := context.WithTimeout(ctx, lsofLimit)
	defer cancel()
	out, err := bounded.Command(ctx, lsof, "-w", "-n", "-P", "-iTCP", "-sTCP:LISTEN", "-F", "n").Output()
	// WHY: 読めないプロセスがあると終了コード1になるので、出力があれば読めたとする
	if err != nil && len(out) == 0 {
		return nil, message.Errorf("待ち受けの一覧を引けない: %w", "cannot list listening ports: %w", err)
	}
	var ports []int
	for _, line := range strings.Split(string(out), "\n") {
		if name, ok := strings.CutPrefix(line, "n"); ok {
			if _, text, err := net.SplitHostPort(name); err == nil {
				if port, err := strconv.Atoi(text); err == nil {
					ports = append(ports, port)
				}
			}
		}
	}
	return ports, nil
}

// WHY: 守りの中から画面の口を叩くと合言葉が読め、要求を足してほかのエージェントに GitHub へ書かせられる
func (s *Studio) shut(ctx context.Context) ([]int, error) {
	listening, err := listeningPorts(ctx)
	if err != nil {
		return nil, err
	}
	needed := s.neededPorts()
	ports := slices.DeleteFunc(append(listening, BoardPort), func(port int) bool { return slices.Contains(needed, port) })
	slices.Sort(ports)
	ports = slices.Compact(ports)
	words := make([]string, len(ports))
	for i, port := range ports {
		words[i] = strconv.Itoa(port)
	}
	if err := os.WriteFile(filepath.Join(s.root, shutName), []byte(strings.Join(words, " ")), 0o600); err != nil {
		return nil, message.Errorf("断つ番号を控えられない: %w", "cannot note the blocked ports: %w", err)
	}
	return ports, nil
}

// WHY: 前の作業の控えが残ると、今の守りが断っていない番号を断っていると読む
func (s *Studio) forgetShut() error {
	if err := os.Remove(filepath.Join(s.root, shutName)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// WHY: 待ち受けを始める前に呼ぶと、守りが番号の一覧を引いた後で開いた口を見落とす
func (s *Studio) Exposed(port int) bool {
	if !oslock.Held(filepath.Join(s.root, workLock)) {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(s.root, shutName))
	return err != nil || !slices.Contains(strings.Fields(string(raw)), strconv.Itoa(port))
}
