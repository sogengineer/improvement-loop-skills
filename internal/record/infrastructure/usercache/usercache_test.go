//declscope:core

package usercache

import "testing"

func TestDirFollowsTheCacheVariableOnlyWhenItIsAbsolute(t *testing.T) {
	t.Setenv("HOME", "/h")
	for given, want := range map[string]string{"/x": "/x/improvement-loop/board", "": "/h/.cache/improvement-loop/board", "x": "/h/.cache/improvement-loop/board"} {
		t.Setenv("XDG_CACHE_HOME", given)
		if got, err := Dir("board"); err != nil || got != want {
			t.Errorf("XDG_CACHE_HOME が %q のとき %s（%s のはず）: %v", given, got, want, err)
		}
	}
}
