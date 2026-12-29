package sample

import "sample/i18n/domain/message"

func PairV() error {
	return message.Errorf("読めない: %w", "Cannot read: %v", load())
}
