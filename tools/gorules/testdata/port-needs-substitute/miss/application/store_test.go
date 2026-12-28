package application

type fakeStore struct{ Saved []string }

func (f *fakeStore) Save(name string) error {
	f.Saved = append(f.Saved, name)
	return nil
}
