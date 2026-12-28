//declscope:core

package budget

import (
	"io/fs"
	"os"
)

func osRepo() fs.FS { return os.DirFS("../../..") }
