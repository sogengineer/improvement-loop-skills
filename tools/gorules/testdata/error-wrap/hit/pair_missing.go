package sample

import "sample/i18n/domain/message"

func PairMissing() error {
	return message.Errorf("読めない", "Cannot read: %w", load())
}
