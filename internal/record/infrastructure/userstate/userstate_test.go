//declscope:core

package userstate

import "testing"

func TestDirFollowsTheStateVariableOnlyWhenItIsAbsolute(t *testing.T) {
	t.Setenv("HOME", "/h")
	for given, want := range map[string]string{"/x": "/x/improvement-loop", "": "/h/.local/state/improvement-loop", "x": "/h/.local/state/improvement-loop"} {
		t.Setenv("XDG_STATE_HOME", given)
		if got, err := Dir(); err != nil || got != want {
			t.Errorf("XDG_STATE_HOME が %q のとき %s（%s のはず）: %v", given, got, want, err)
		}
	}
}
