//declscope:core

package archrule

const LayerTableFile = "tools/gorules/rules.go"

var Layers = []string{"domain", "application", "infrastructure", "interface"}

var DomainStdAllowed = []string{
	"bytes", "errors", "fmt", "maps", "math", "regexp", "slices", "sort", "strconv", "strings", "unicode", "unicode/utf8",
}

var ApplicationStdForbidden = []string{
	"archive/tar", "archive/zip", "flag", "io/ioutil", "log", "os/exec", "os/signal", "syscall", "time",
	"net", "net/http", "net/http/httptest", "net/rpc", "net/smtp", "net/textproto",
}

var ApplicationSelectorForbidden = map[string][]string{
	"os":  {"Args", "Exit", "Stdin", "Stdout", "Stderr", "CreateTemp", "MkdirTemp", "TempDir", "StartProcess"},
	"fmt": {"Print", "Printf", "Println", "Scan", "Scanf", "Scanln"},
}

const (
	HarnessDir = "internal/harness"
	RunnerDir  = "internal/runner"
	EngineDir  = "internal/engine"
)

var RunnerMayUseEngine = map[string][]string{
	"application": {"internal/engine/application"},
	"domain":      {"internal/engine/domain/step"},
}

// WHY: 記録はランナーとエンジンの両方が使う土台なので、どちらも参照させない
var SealedDirs = map[string][]string{
	"internal/record": {RunnerDir, HarnessDir, "internal/engine"},
	"internal/engine": {RunnerDir},
}

var ScannedDirs = []string{"cmd", "internal"}
