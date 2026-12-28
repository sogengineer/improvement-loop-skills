package progress

type Slice struct {
	id    string
	needs []string
	files []string
}

func NewSlice(id string, needs, files []string) Slice {
	return Slice{id: id, needs: append([]string(nil), needs...), files: append([]string(nil), files...)}
}

func (s Slice) ID() string      { return s.id }
func (s Slice) Needs() []string { return append([]string(nil), s.needs...) }
func (s Slice) Files() []string { return append([]string(nil), s.files...) }
