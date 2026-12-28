package sample

type entry struct{ name string }

var entries = []entry{{"a"}, {"b"}}

func At(i int) entry { return entries[i] }

func IndexOf(name string) int {
	for i := range entries {
		if entries[i].name == name {
			return i
		}
	}
	return -1
}
