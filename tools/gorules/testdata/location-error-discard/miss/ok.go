package sample

import (
	"fmt"
	"os"
	"path/filepath"
)

func Temp() (string, error) {
	tmp, err := os.MkdirTemp("", "mutant-")
	if err != nil {
		return "", fmt.Errorf("一時のフォルダを作れない: %w", err)
	}
	return tmp, nil
}

func Cache() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".cache")
}

func Rel(src, p string) string {
	rel, _ := filepath.Rel(src, p) // WHY: 字だけで決まる関数は場所を返す関数に入れない
	return rel
}
