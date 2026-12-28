package sample

func Abs(n int) (int, error) { return n, nil }

func Executable() (string, error) { return "", nil }

func Use() int {
	v, _ := Abs(1)          // WHY: 自前の Abs は場所を返さない
	name, _ := Executable() // WHY: 自前の Executable は OS の場所を読まない
	return v + len(name)
}
