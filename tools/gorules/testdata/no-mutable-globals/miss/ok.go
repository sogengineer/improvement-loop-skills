package sample

var table = map[string]int{"a": 1}

var name = "x"

func Lookup(k string) int { return table[k] }

func Local() string {
	name := "y"
	name = name + "z"
	return name
}

type S struct{ N int }

func Make() S {
	s := S{}
	s.N = 3
	return s
}
