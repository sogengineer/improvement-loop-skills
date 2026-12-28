//declscope:core

package record

import "github.com/sogengineer/improvement-loop-skills/internal/record/domain"

type RecordPort interface {
	Load() (domain.Record, error)
	Append(e domain.Entry) (domain.Record, error)
	Entries() ([]domain.Entry, error)
}

type RecordReader interface {
	Entries() ([]domain.Entry, error)
}
