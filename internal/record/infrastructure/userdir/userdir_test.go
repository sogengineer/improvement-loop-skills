//declscope:core

package userdir

import "testing"

func TestBaseFollowsTheVariableOnlyWhenItIsAbsolute(t *testing.T) {
	t.Setenv("HOME", "/h")
	for given, want := range map[string]string{"/x": "/x", "": "/h/.a/b", "x": "/h/.a/b"} {
		t.Setenv("SOME_HOME", given)
		if got, err := Base("SOME_HOME", ".a/b"); err != nil || got != want {
			t.Errorf("変数が %q のとき %s（%s のはず）: %v", given, got, want, err)
		}
	}
}
