package application

import "os"

func Apply(entry string) error {
	return os.WriteFile("events.jsonl", []byte(entry), 0o644)
}
