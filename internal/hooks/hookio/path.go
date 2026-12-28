//declscope:core

package hookio

import (
	"io/fs"
	"os"
	"sort"
	"strings"
)

func IsAbs(p string) bool {
	return strings.HasPrefix(p, "/")
}

func Join(a string, parts ...string) string {
	path := a
	for _, b := range parts {
		switch {
		case IsAbs(b):
			path = b
		case path == "" || strings.HasSuffix(path, "/"):
			path += b
		default:
			path += "/" + b
		}
	}
	return path
}

func Split(p string) (string, string) {
	i := strings.LastIndex(p, "/") + 1
	head, tail := p[:i], p[i:]
	if head != "" && head != strings.Repeat("/", len(head)) {
		head = strings.TrimRight(head, "/")
	}
	return head, tail
}

func Basename(p string) string {
	return p[strings.LastIndex(p, "/")+1:]
}

func Dirname(p string) string {
	head, _ := Split(p)
	return head
}

func Normpath(p string) string {
	if p == "" {
		return "."
	}
	initial := 0
	if strings.HasPrefix(p, "/") {
		initial = 1
		if strings.HasPrefix(p, "//") && !strings.HasPrefix(p, "///") {
			initial = 2
		}
	}
	var out []string
	for _, comp := range strings.Split(p, "/") {
		switch {
		case comp == "" || comp == ".":
		case comp != ".." || (initial == 0 && len(out) == 0) || (len(out) > 0 && out[len(out)-1] == ".."):
			out = append(out, comp)
		case len(out) > 0:
			out = out[:len(out)-1]
		}
	}
	joined := strings.Repeat("/", initial) + strings.Join(out, "/")
	if joined == "" {
		return "."
	}
	return joined
}

func Getwd() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", Fail("作業ディレクトリを読めない: %v", err)
	}
	return wd, nil
}

func Abspath(p string) (string, error) {
	if !IsAbs(p) {
		wd, err := Getwd()
		if err != nil {
			return "", err
		}
		p = Join(wd, p)
	}
	return Normpath(p), nil
}

func absParts(p string) ([]string, error) {
	abs, err := Abspath(p)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, x := range strings.Split(abs, "/") {
		if x != "" {
			out = append(out, x)
		}
	}
	return out, nil
}

func Relpath(path, start string) (string, error) {
	if path == "" {
		return "", Fail("relpath に空のパスを渡した")
	}
	s, err := absParts(start)
	if err != nil {
		return "", err
	}
	t, err := absParts(path)
	if err != nil {
		return "", err
	}
	i := 0
	for i < len(s) && i < len(t) && s[i] == t[i] {
		i++
	}
	var rel []string
	for j := i; j < len(s); j++ {
		rel = append(rel, "..")
	}
	rel = append(rel, t[i:]...)
	if len(rel) == 0 {
		return ".", nil
	}
	return strings.Join(rel, "/"), nil
}

func Commonpath(paths ...string) (string, bool) {
	if len(paths) == 0 {
		return "", false
	}
	abs := IsAbs(paths[0])
	var split [][]string
	for _, p := range paths {
		if IsAbs(p) != abs {
			return "", false
		}
		var parts []string
		for _, c := range strings.Split(p, "/") {
			if c != "" && c != "." {
				parts = append(parts, c)
			}
		}
		split = append(split, parts)
	}
	sort.Slice(split, func(i, j int) bool { return lessParts(split[i], split[j]) })
	s1, s2 := split[0], split[len(split)-1]
	common := s1
	for i := range s1 {
		if s1[i] != s2[i] {
			common = s1[:i]
			break
		}
	}
	prefix := ""
	if abs {
		prefix = "/"
	}
	return prefix + strings.Join(common, "/"), true
}

func lessParts(a, b []string) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return len(a) < len(b)
}

// WHY: filepath.EvalSymlinks は無いパスで失敗するので、無い所から先は字のまま残す
func Realpath(p string) (string, error) {
	path, _ := joinReal("", p, map[string]*string{})
	return Abspath(path)
}

func joinReal(path, rest string, seen map[string]*string) (string, bool) {
	if IsAbs(rest) {
		rest = rest[1:]
		path = "/"
	}
	for rest != "" {
		var name string
		name, rest, _ = strings.Cut(rest, "/")
		if name == "" || name == "." {
			continue
		}
		if name == ".." {
			if path != "" {
				var last string
				path, last = Split(path)
				if last == ".." {
					path = Join(path, "..", "..")
				}
			} else {
				path = ".."
			}
			continue
		}
		next := Join(path, name)
		info, err := os.Lstat(next)
		if err != nil || info.Mode()&fs.ModeSymlink == 0 {
			path = next
			continue
		}
		if known, ok := seen[next]; ok {
			if known != nil {
				path = *known
				continue
			}
			return Join(next, rest), false
		}
		seen[next] = nil
		target, err := os.Readlink(next)
		if err != nil {
			path = next
			continue
		}
		var ok bool
		path, ok = joinReal(path, target, seen)
		if !ok {
			return Join(path, rest), false
		}
		resolved := path
		seen[next] = &resolved
	}
	return path, true
}
