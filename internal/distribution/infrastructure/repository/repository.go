//declscope:core

package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/distribution/application"
	"github.com/sogengineer/improvement-loop-skills/internal/distribution/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/agentsettings"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/check"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

const (
	commandLimit = 30 * time.Second
	configKey    = "improvement-loop.config"
)

type repository struct{ dir string }

func NewRepository(dir string) application.Repository { return repository{dir: dir} }

func output(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandLimit)
	defer cancel()
	cmd := bounded.Command(ctx, name, args...)
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(errOut.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

func (r repository) Root() (string, bool) { return agentsettings.New("claude").MainRoot(r.dir) }

func (r repository) Origin(root string) string { return source.PullBase(root) }

func (r repository) Installed(program string) bool {
	_, err := exec.LookPath(program)
	return err == nil
}

func (r repository) Hosted(origin string) (application.Hosted, error) {
	raw, err := output("gh", "repo", "view", origin, "--json", "nameWithOwner,defaultBranchRef,description,viewerPermission")
	if err != nil {
		return application.Hosted{}, err
	}
	var view struct {
		Name       string `json:"nameWithOwner"`
		Summary    string `json:"description"`
		Permission string `json:"viewerPermission"`
		Branch     struct {
			Name string `json:"name"`
		} `json:"defaultBranchRef"`
	}
	if err := json.Unmarshal([]byte(raw), &view); err != nil {
		return application.Hosted{}, message.Errorf("gh の返事を読めない: %w", "Cannot read the answer from gh: %w", err)
	}
	return application.Hosted{Repo: view.Name, Branch: view.Branch.Name, Summary: view.Summary, Permission: view.Permission}, nil
}

func (r repository) Owns(root, project string) bool {
	main, ok := agentsettings.New("claude").MainRoot(project)
	return ok && main == root
}

func (r repository) Facts(root string) domain.Facts {
	var files, tools []string
	entries, _ := os.ReadDir(root) // WHY: 読めなければ候補が出ず、検査のコマンドを人に聞く
	for _, e := range entries {
		files = append(files, e.Name())
	}
	if _, err := os.Stat(filepath.Join(root, "bin", "rails")); err == nil {
		files = append(files, "bin/rails")
	}
	for _, tool := range []string{"pnpm", "corepack"} {
		if r.Installed(tool) {
			tools = append(tools, tool)
		}
	}
	var manifest struct {
		Scripts         map[string]string `json:"scripts"`
		Dependencies    map[string]any    `json:"dependencies"`
		DevDependencies map[string]any    `json:"devDependencies"`
	}
	if raw, err := os.ReadFile(filepath.Join(root, "package.json")); err == nil {
		_ = json.Unmarshal(raw, &manifest) // WHY: 壊れた package.json からは候補を出さないだけ
	}
	makefile, _ := os.ReadFile(filepath.Join(root, "Makefile")) // WHY: 無ければ目標が無いのと同じ
	return domain.NewFacts(files, manifest.Scripts, len(manifest.Dependencies)+len(manifest.DevDependencies) > 0, string(makefile), tools)
}

func (r repository) CheckTable(root string) bool { return check.HasTable(root) }

func (r repository) ReviewerReady() bool {
	_, err := output("codex", "login", "status")
	return err == nil
}

func (r repository) Drift(root, main string) (string, int) {
	branch, _ := output("git", "-C", root, "rev-parse", "--abbrev-ref", "HEAD")                                    // WHY: 読めなければ main 以外として知らせる
	count, _ := output("git", "-C", root, "rev-list", "--count", "refs/heads/"+main+"..refs/remotes/origin/"+main) // WHY: 手元に main が無ければ数えない
	behind, _ := strconv.Atoi(count)                                                                               // WHY: 数えられなければ 0
	return branch, behind
}

func (r repository) Remembered() string {
	config, _ := output("git", "-C", r.dir, "config", "--local", "--get", configKey) // WHY: 書いていないと終了コード1で、空と読む
	return config
}

func (r repository) Remember(root, config string) error {
	if _, err := output("git", "-C", root, "config", "--local", configKey, config); err != nil {
		return message.Errorf("設定の場所を git config に書けない: %w", "Cannot record where the settings are in git config: %w", err)
	}
	return nil
}
