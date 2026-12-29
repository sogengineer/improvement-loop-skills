package sample

import "sample/i18n/domain/message"

func PairW() error {
	return message.Errorf("%s を読めない: %w", "Cannot read (%[2]w): %[1]s", "a.yaml", load())
}
