//declscope:core

package source

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

const subjectLimit = 3 * time.Second

// WHY: 記録の字をそのまま git に渡すと、- で始まる字が別の引数として読まれる
var commitHash = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

// WHY: コミットの中身は変わらないので、読めた1行目は使い回す。読めなかった物は次も聞く
func (s *Source) Subjects(hashes []string) map[string]string {
	s.said.Lock()
	defer s.said.Unlock()
	var ask []string
	for _, h := range hashes {
		if s.subjects[h] == "" && commitHash.MatchString(h) {
			ask = append(ask, h)
		}
	}
	if len(ask) > 0 {
		s.askSubjects(ask)
	}
	out := map[string]string{}
	for _, h := range hashes {
		out[h] = s.subjects[h]
	}
	return out
}

func (s *Source) askSubjects(hashes []string) {
	pinned, err := s.pinned()
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), subjectLimit)
	defer cancel()
	args := append([]string{"-C", pinned.Project, "log", "--no-walk", "--ignore-missing", "--format=%H%x00%s"}, hashes...)
	out, err := bounded.Command(ctx, "git", args...).Output()
	if err != nil {
		return
	}
	if s.subjects == nil {
		s.subjects = map[string]string{}
	}
	for _, line := range strings.Split(string(out), "\n") {
		full, subject, ok := strings.Cut(line, "\x00")
		if !ok {
			continue
		}
		// WHY: git は同じコミットを1回しか出さないので、長さの違う字で聞いた分も全部に入れる
		for _, h := range hashes {
			if strings.HasPrefix(full, h) {
				s.subjects[h] = subject
			}
		}
	}
}
