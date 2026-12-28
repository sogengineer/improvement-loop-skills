//declscope:core

package script

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// WHY: 台本の場所を偽のプログラムへ渡す環境変数。起こされる側は引数を本物と同じに保つので、台本は引数で渡せない
const Env = "LOOP_FAKE_SCRIPT"

const (
	StartsFile    = "starts.jsonl"
	OverlapsFile  = "overlaps.jsonl"
	ActiveDir     = "active"
	CountsFile    = "counts.json"
	GitHubFile    = "github.json"
	PublishesFile = "publishes.jsonl"
	KillsFile     = "kills.jsonl"
	CIAsksFile    = "ci_asks.jsonl"
)

const (
	DoReply      = "reply"
	DoAsk        = "ask"
	DoSymbolAsk  = "symbol_ask"
	DoRefuse     = "refuse"
	DoCrash      = "crash"
	DoHang       = "hang"
	DoDenied     = "denied"
	DoDeniedOK   = "denied_ok"
	DoUsageLimit = "usage_limit"
	DoProvider   = "provider"
	DoFinding    = "finding"
	DoUnmet      = "unmet"
	DoPremise    = "premise_miss"
	DoFlaky      = "flaky"
)

type Rule struct {
	Step  string `json:"step"`
	Lane  string `json:"lane,omitempty"`
	Agent string `json:"agent,omitempty"`
	Do    string `json:"do"`
	On    []int  `json:"on,omitempty"`
}

type PublishRule struct {
	On   []int  `json:"on"`
	At   string `json:"at,omitempty"`
	Fail bool   `json:"fail,omitempty"`
}

type Script struct {
	Scratch    string        `json:"scratch"`
	Repo       string        `json:"repo"`
	Theme      string        `json:"theme"`
	Second     string        `json:"second,omitempty"`
	Rules      []Rule        `json:"rules,omitempty"`
	Publish    []PublishRule `json:"publish,omitempty"`
	GitHubAuth string        `json:"github_auth,omitempty"`
	CIFail     int           `json:"ci_fail,omitempty"`
	Denied     string        `json:"denied"`
	ResetAt    int64         `json:"reset_at,omitempty"`
}

func Load(path string) (Script, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Script{}, fmt.Errorf("台本を読めない: %w", err)
	}
	var s Script
	if err := json.Unmarshal(raw, &s); err != nil {
		return Script{}, fmt.Errorf("台本の形が違う: %w", err)
	}
	return s, nil
}

// WHY: 読み手が書きかけを読まないよう、一時のファイルに書いてから名前を替える
func Replace(path string, raw []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("%s を書けない: %w", filepath.Base(path), err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("%s を置けない: %w", filepath.Base(path), err)
	}
	return nil
}

func (s Script) Behavior(agent, step, lane string, count int) string {
	for _, r := range s.Rules {
		if r.Step != step || (r.Lane != "" && r.Lane != lane) || (r.Agent != "" && r.Agent != agent) {
			continue
		}
		if len(r.On) == 0 || contains(r.On, count) {
			return r.Do
		}
	}
	return DoReply
}

func (s Script) PublishRuleFor(count int) PublishRule {
	for _, r := range s.Publish {
		if contains(r.On, count) {
			return r
		}
	}
	return PublishRule{}
}

func contains(list []int, n int) bool {
	for _, v := range list {
		if v == n {
			return true
		}
	}
	return false
}

// WHY: JSON の欄の名が gh pr list --json と違うと、本物の loopctl が PR を読めない
type PullRequest struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	Draft  bool   `json:"isDraft"`
	Head   string `json:"headRefName"`
	OID    string `json:"headRefOid,omitempty"`
	Base   string `json:"baseRefName"`
	State  string `json:"state"`
	Title  string `json:"title"`
	Body   string `json:"body"`
}

type GitHub struct {
	PullRequests []PullRequest `json:"prs"`
	CIHeads      []string      `json:"ci_heads,omitempty"`
}

func LoadGitHub(scratch string) (GitHub, error) {
	raw, err := os.ReadFile(filepath.Join(scratch, GitHubFile))
	if os.IsNotExist(err) {
		return GitHub{}, nil
	}
	if err != nil {
		return GitHub{}, fmt.Errorf("偽の GitHub を読めない: %w", err)
	}
	var g GitHub
	if err := json.Unmarshal(raw, &g); err != nil {
		return GitHub{}, fmt.Errorf("偽の GitHub の形が違う: %w", err)
	}
	return g, nil
}

func SaveGitHub(scratch string, g GitHub) error {
	raw, err := json.Marshal(g)
	if err != nil {
		return fmt.Errorf("偽の GitHub を作れない: %w", err)
	}
	return Replace(filepath.Join(scratch, GitHubFile), raw)
}

func AppendLine(scratch, name string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("控えを作れない: %w", err)
	}
	f, err := os.OpenFile(filepath.Join(scratch, name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("控えを開けない: %w", err)
	}
	defer func() {
		_ = f.Close() // WHY: 追記は Write の誤りで分かる
	}()
	if _, err := f.Write(append(raw, '\n')); err != nil {
		return fmt.Errorf("控えを書けない: %w", err)
	}
	return nil
}

type Start struct {
	Name  string   `json:"name"`
	Argv  []string `json:"argv"`
	Brief string   `json:"brief"`
	Cwd   string   `json:"cwd"`
	Pid   int      `json:"pid"`
	Step  string   `json:"step"`
	Lane  string   `json:"lane"`
}
