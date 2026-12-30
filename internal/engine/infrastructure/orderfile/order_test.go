//declscope:core

package orderfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/stepfile"
)

func TestReadMapsEveryFieldTheWrapperUses(t *testing.T) {
	raw, err := stepfile.EncodeOrder(stepfile.Order{Loop: "l", Project: "p", Round: 2, Lane: "r2/t/s", Token: 5, Step: "implement", Theme: "t", Slice: "s", Attempt: 3, Model: "m", Seat: "x", Cwd: "/w", Dirs: []string{"/d"}, ResultPath: "/r"})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "order.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	o, err := Read(path)
	if err != nil || o.Lane != "r2/t/s" || o.Token != 5 || o.Step != "implement" || o.Slice != "s" || o.Attempt != 3 || o.ResultPath != "/r" || o.Dirs[0] != "/d" {
		t.Fatalf("%+v %v", o, err)
	}
}

func TestAnotherFormatVersionIsReportedAsErrFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "order.json")
	if err := os.WriteFile(path, []byte(`{"format":99}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(path); !errors.Is(err, ErrFormat) {
		t.Fatalf("誤り %v", err)
	}
}

func TestTheBranchAndTheLeaseSurviveTheOrderFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "order.json")
	if err := NewWriter().Write(path, shape.Order{Theme: "t", Branch: "add-x"}, 7000); err != nil {
		t.Fatal(err)
	}
	if o, err := Read(path); err != nil || o.Branch != "add-x" || o.LeaseUntil != 7000 {
		t.Fatalf("%+v %v", o, err)
	}
}
