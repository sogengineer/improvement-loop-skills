package worktree

import (
	"context"
	"path/filepath"
	"testing"
)

func TestTheFreeSpaceIsReadFromTheAvailableColumnInBytes(t *testing.T) {
	const head = "Filesystem     1024-blocks      Used Available Capacity  Mounted on\n"
	for out, want := range map[string]int64{
		head + "/dev/disk3s5     971350180 900000000  41943040    96%    /System/Volumes/Data\n": 41943040 * 1024,
		head + "//me@nas/a 12 b  971350180 900000000         7   100%    /Volumes/a 12 b\n":      7 * 1024,
		head + "//me@nas/a 12 50% b  971350180 900000000     5   100%    /Volumes/a 12 50% b\n":  5 * 1024,
	} {
		if got, err := parseSpace(out); err != nil || got != want {
			t.Errorf("%q の空きが %d（期待 %d）: %v", out, got, want, err)
		}
	}
	for _, bad := range []string{"", head, head + "/dev/x 1 1 99999999999999999999 1% /\n", head + "/dev/x 1 1 9223372036854775807 1% /\n"} {
		if got, err := parseSpace(bad); err == nil {
			t.Errorf("読めない出力 %q を空き %d と読んだ", bad, got)
		}
	}
}

func TestTheFreeSpaceOfAPlaceNotMadeYetIsMeasuredAtItsParent(t *testing.T) {
	if _, err := NewWorktree("", "").FreeSpace(context.Background(), filepath.Join(t.TempDir(), "not", "made", "yet")); err != nil {
		t.Fatal(err)
	}
}
