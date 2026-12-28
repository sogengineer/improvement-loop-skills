//go:build unix

//declscope:namespace pulled

package scenario

import "testing"

func TestAPersonsCommitBesideAnUnpublishedFixFromASliceIsRefused(t *testing.T) {
	s := pulledNew(t)
	a, _ := s.pushed()
	s.git(s.o.Cwd, "checkout", "-q", "--detach", a)
	fix := s.commit(s.o.Cwd)
	s.git(s.o.Cwd, "checkout", "-q", s.branch)
	s.git(s.o.Cwd, "merge", "-q", "--no-ff", "--no-edit", fix)
	h := s.humanAdds()
	s.refused(s.checked(), h)
}

func TestAMainMergeAPersonRemovedIsNotPushedBackAfterASliceMovedTheTheme(t *testing.T) {
	s := pulledNew(t)
	_, b := s.pushed()
	s.mainMoves()
	if p := s.checked(); p.Refused != "" || s.remote() == b {
		t.Fatalf("main の取り込みが公開されない: %+v", p)
	}
	merged := s.remote()
	s.git(s.o.Cwd, "reset", "-q", "--hard", b)
	s.git(s.o.Cwd, "merge", "-q", "--no-ff", "--no-edit", merged)
	if s.local() == merged {
		t.Fatal("スライスの列に置き換わっていない")
	}
	s.push(s.human(b))
	s.refused(s.checked(), b)
}
