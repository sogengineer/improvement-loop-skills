//declscope:core

package makework

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/videomake"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

const (
	ghLimit  = 2 * time.Minute
	pullName = "pr.json"
)

type pullFile struct {
	Title  string `json:"title"`
	Number int    `json:"number"`
	Head   string `json:"head"`
	URL    string `json:"url"`
}

func ghOutput(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, ghLimit)
	defer cancel()
	out, err := bounded.Command(ctx, "gh", args...).Output()
	if err != nil {
		return nil, message.Errorf("PR の材料を GitHub から読めない: %w", "cannot read the PR material from GitHub: %w", err)
	}
	return out, nil
}

// WHY: pr.json を最後に書く。あれば3つとも揃っていて、続きからは読み直さず head も変わらない
func exportMaterial(ctx context.Context, dir string, target videomake.Target) (head string, err error) {
	var pull pullFile
	raw, err := os.ReadFile(filepath.Join(dir, pullName))
	if err == nil && json.Unmarshal(raw, &pull) == nil && pull.Head != "" {
		return pull.Head, nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", message.Errorf("材料を読めない: %w", "cannot read the material: %w", err)
	}
	number := strconv.Itoa(target.Number())
	view, err := ghOutput(ctx, "pr", "view", number, "-R", target.Repo(), "--json", "title,number,headRefOid,url,body")
	if err != nil {
		return "", err
	}
	var seen struct {
		pullFile
		HeadRefOid string `json:"headRefOid"`
		Body       string `json:"body"`
	}
	if err := json.Unmarshal(view, &seen); err != nil || seen.HeadRefOid == "" {
		return "", message.Errorf("GitHub の返事から PR を読めない", "cannot read the PR from the GitHub reply")
	}
	diff, err := ghOutput(ctx, "pr", "diff", number, "-R", target.Repo())
	if err != nil {
		return "", err
	}
	seen.Head = seen.HeadRefOid
	whole, err := json.Marshal(seen.pullFile)
	if err != nil {
		return "", message.Errorf("材料を組み立てられない: %w", "cannot assemble the material: %w", err)
	}
	for _, file := range []struct {
		name string
		body []byte
	}{{"body.md", []byte(seen.Body)}, {"diff.patch", diff}, {pullName, whole}} {
		if err := source.ReplaceFile(filepath.Join(dir, file.name), file.body); err != nil {
			return "", err
		}
	}
	return seen.Head, nil
}
