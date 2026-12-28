package platform

import "syscall"

//declscope:shared
func translated() bool {
	v, err := syscall.Sysctl("sysctl.proc_translated")
	if err != nil {
		return false // WHY: この sysctl の無い macOS（Rosetta を持たない版・Intel の機械）は訳されていない
	}
	return len(v) > 0 && v[0] == 1
}
