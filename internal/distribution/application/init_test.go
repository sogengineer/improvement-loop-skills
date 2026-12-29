//declscope:core

package application_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/distribution/application"
	"github.com/sogengineer/improvement-loop-skills/internal/distribution/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

type fakeRepository struct {
	noRoot, reviewer, table bool
	elsewhere               bool
	origin                  string
	missing                 []string
	hosted                  application.Hosted
	remembered, branch      string
	behind                  int
	did                     *[]string
}

func (f *fakeRepository) Root() (string, bool)                      { return "/p", !f.noRoot }
func (f *fakeRepository) Origin(string) string                      { return f.origin }
func (f *fakeRepository) Installed(program string) bool             { return !slices.Contains(f.missing, program) }
func (f *fakeRepository) Hosted(string) (application.Hosted, error) { return f.hosted, nil }
func (f *fakeRepository) Owns(_, _ string) bool                     { return !f.elsewhere }
func (f *fakeRepository) CheckTable(string) bool                    { return f.table }
func (f *fakeRepository) ReviewerReady() bool                       { return f.reviewer }
func (f *fakeRepository) Drift(_, _ string) (string, int)           { return f.branch, f.behind }
func (f *fakeRepository) Remembered() string                        { return f.remembered }

func (f *fakeRepository) Facts(string) domain.Facts {
	return domain.NewFacts([]string{"go.mod"}, nil, false, "", nil)
}

func (f *fakeRepository) Remember(_, config string) error {
	*f.did = append(*f.did, "remember "+config)
	return nil
}

type fakeFolder struct {
	previous   application.Previous
	found      bool
	unregister error
	did        *[]string
}

func (f *fakeFolder) Previous(string) (application.Previous, bool, error) {
	return f.previous, f.found, nil
}

func (f *fakeFolder) Place(string) (string, string, error) {
	return "/r/new", "/r/new/config.yaml", nil
}

func (f *fakeFolder) Register(string) error { return f.unregister }

func (f *fakeFolder) Draft(p application.Plan) (application.Draft, error) {
	*f.did = append(*f.did, "draft")
	return application.Draft{Config: p.Config}, nil
}

func (f *fakeFolder) Write(application.Draft) error {
	*f.did = append(*f.did, "write")
	return nil
}

type fakeFinisher struct {
	needed bool
	failed error
	did    *[]string
	asked  []message.Language
}

func (f *fakeFinisher) Needed(l message.Language) (bool, error) {
	f.asked = append(f.asked, l)
	return f.needed, nil
}

func (f *fakeFinisher) Finish(l message.Language) error {
	f.asked = append(f.asked, l)
	*f.did = append(*f.did, "finish")
	return f.failed
}

type world struct {
	repo     *fakeRepository
	folder   *fakeFolder
	finisher *fakeFinisher
	did      *[]string
}

func newWorld() world {
	did := &[]string{}
	return world{did: did,
		repo: &fakeRepository{did: did, origin: "https://github.com/o/app", branch: "main",
			hosted: application.Hosted{Repo: "o/app", Branch: "main", Permission: "WRITE"}},
		folder:   &fakeFolder{did: did},
		finisher: &fakeFinisher{did: did, needed: true}}
}

func (w world) initializer() application.Initializer {
	return application.NewInitializer(w.repo, w.folder, w.finisher, message.English)
}

func (w world) survey(t *testing.T) application.Plan {
	t.Helper()
	p, err := w.initializer().Survey("/r/old/config.yaml", "")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func said(warnings []message.Text) string {
	lines := make([]string, 0, len(warnings))
	for _, w := range warnings {
		lines = append(lines, w.In(message.Japanese))
	}
	return strings.Join(lines, "\n")
}

func previous() application.Previous {
	return application.Previous{Config: "/r/old/config.yaml", Reports: "/r/old", Repo: "o/app", Project: "/q", MainBranch: "trunk",
		Check: "make check", Agent: "claude -p", Rounds: 5, Themes: 1, Language: message.Japanese}
}

func TestNothingIsCreatedWhenTheFinishFails(t *testing.T) {
	w := newWorld()
	w.finisher.failed = errors.New("失敗")
	unregistered, err := w.initializer().Create(w.survey(t))
	if !errors.Is(err, w.finisher.failed) || unregistered != nil || !slices.Equal(*w.did, []string{"draft", "finish"}) {
		t.Fatalf("仕上げの失敗の後に作った %v %v", *w.did, err)
	}
}

func TestCreationRunsInOrderAndAFailedRegistrationOnlyReports(t *testing.T) {
	w := newWorld()
	w.folder.unregister = errors.New("足せない")
	unregistered, err := w.initializer().Create(w.survey(t))
	if err != nil || unregistered == nil || !slices.Equal(*w.did, []string{"draft", "finish", "write", "remember /r/new/config.yaml"}) {
		t.Fatalf("順番 %v %v %v", *w.did, unregistered, err)
	}
}

func TestANewPlanTakesTheCandidatesAndTheReviewerOnlyWhenConnected(t *testing.T) {
	w := newWorld()
	p := w.survey(t)
	if p.Check.Line() != "go vet ./... && go test ./..." || p.Review != "" || p.Rounds != 3 || p.Agent != "claude -p --permission-mode auto" {
		t.Fatalf("%+v", p)
	}
	w.repo.reviewer = true
	if p = w.survey(t); p.Review != "codex exec --sandbox read-only" {
		t.Fatalf("独立レビュー %q", p.Review)
	}
}

func TestTheAskedLanguageComesFirstThenThePreviousLoopThenTheMachine(t *testing.T) {
	for _, c := range []struct{ asked, previous, want message.Language }{
		{"", "", message.English},
		{message.Japanese, "", message.Japanese},
		{"", message.Japanese, message.Japanese},
		{message.English, message.Japanese, message.English},
	} {
		w := newWorld()
		w.folder.previous, w.folder.found = previous(), c.previous != ""
		p, err := w.initializer().Survey("/r/old/config.yaml", c.asked)
		if err != nil {
			t.Fatal(err)
		}
		if unregistered, err := w.initializer().Create(p); err != nil || unregistered != nil {
			t.Fatal(err, unregistered)
		}
		if p.Language != c.want || !slices.Equal(w.finisher.asked, []message.Language{c.want, c.want}) {
			t.Errorf("指定 %q・前のループ %q: %q、仕上げには %q", c.asked, c.previous, p.Language, w.finisher.asked)
		}
	}
}

func TestThePreviousConfigIsInheritedAndAStartedLoopGetsANewFolder(t *testing.T) {
	w := newWorld()
	w.folder.previous, w.folder.found = previous(), true
	p := w.survey(t)
	if p.Config != "/r/old/config.yaml" || p.Check.Line() != "make check" || p.Project != "/q" || p.Rounds != 5 || p.Review != "" {
		t.Fatalf("始めていない前のループ %+v", p)
	}
	w.folder.previous.Started = true
	p = w.survey(t)
	if p.Config != "/r/new/config.yaml" || !strings.Contains(said(p.Warnings), "前のループがまだ途中") {
		t.Fatalf("始めた前のループ %+v", p)
	}
	w.folder.previous.Finished = true
	if p = w.survey(t); strings.Contains(said(p.Warnings), "まだ途中") {
		t.Fatalf("終わったループを途中と言った %v", p.Warnings)
	}
}

func TestThePreviousConfigOfAnotherCheckoutIsCopiedNotRewritten(t *testing.T) {
	w := newWorld()
	w.folder.previous, w.folder.found, w.repo.elsewhere = previous(), true, true
	if p := w.survey(t); p.Project != "/p" || p.Config != "/r/new/config.yaml" || p.Check.Line() != "make check" || p.MainBranch != "trunk" {
		t.Fatalf("別のチェックアウトの設定を、そのまま使うか書き直す %+v", p)
	}
}

func TestAMissingPreviousConfigMakesANewOne(t *testing.T) {
	w := newWorld()
	w.repo.remembered = "/gone/config.yaml"
	p, err := w.initializer().Survey("", "")
	if err != nil || p.Missing != "/gone/config.yaml" || p.Previous != nil || p.Config != "/r/new/config.yaml" {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestTheCheckoutIsWarnedAboutButNotRefused(t *testing.T) {
	w := newWorld()
	w.repo.branch, w.repo.behind = "feature/x", 2
	p := w.survey(t)
	if got := said(p.Warnings); len(p.Warnings) != 2 || !strings.Contains(got, "feature/x") || !strings.Contains(got, "2 コミット") {
		t.Fatalf("%q", got)
	}
}

func TestEverySurveyRefusalIsToldApart(t *testing.T) {
	cases := map[error]func(w world){
		application.ErrNotRepository:   func(w world) { w.repo.noRoot = true },
		application.ErrNotGitHub:       func(w world) { w.repo.origin = "" },
		application.ErrNoGh:            func(w world) { w.repo.missing = []string{"gh"} },
		application.ErrNoPermission:    func(w world) { w.repo.hosted.Permission = "READ" },
		application.ErrNoCommit:        func(w world) { w.repo.hosted.Branch = "" },
		application.ErrNoClaude:        func(w world) { w.repo.missing = []string{"claude"} },
		application.ErrOtherRepository: func(w world) { w.folder.previous.Repo, w.folder.found = "o/other", true },
		application.ErrRunnerRunning: func(w world) {
			w.folder.previous, w.folder.found = previous(), true
			w.folder.previous.Running = true
		},
	}
	for want, arrange := range cases {
		w := newWorld()
		arrange(w)
		if p, err := w.initializer().Survey("/r/old/config.yaml", ""); !errors.Is(err, want) || p.Language == "" {
			t.Errorf("%v で断らないか、理由を出す言語を返さない: %q %v", want, p.Language, err)
		}
	}
}
