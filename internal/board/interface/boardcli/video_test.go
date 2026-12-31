//declscope:core

package boardcli

import (
	"bytes"
	"testing"
)

func TestVideoRunsOnlyTheThreeShapesAndIgnoresAWorkThatIsGone(t *testing.T) {
	for _, name := range []string{"HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(name, t.TempDir())
	}
	for _, args := range [][]string{nil, {"work"}, {"engine", "x"}, {"sample", "3", "fast"}, {"sample", "3", "0"}, {"drop", "1"}} {
		var out, log bytes.Buffer
		if code := Video(args, nil, &out, &log); code != exitUsage || log.Len() == 0 {
			t.Errorf("%v: %d %q", args, code, log.String())
		}
	}
	var out, log bytes.Buffer
	if code := Video([]string{"work", "gone"}, nil, &out, &log); code != exitOK {
		t.Fatal(code, log.String())
	}
}
