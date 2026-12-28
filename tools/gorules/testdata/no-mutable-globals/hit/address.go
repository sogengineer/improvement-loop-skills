package sample

type row struct{ name string }

var table = []row{{"a"}, {"b"}}

func At(i int) *row {
	return &table[i]
}
