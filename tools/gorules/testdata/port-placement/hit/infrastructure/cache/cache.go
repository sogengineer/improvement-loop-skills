package cache

func Use() int {
	type getter interface{ Get() int }
	var g getter
	if g == nil {
		return 0
	}
	return g.Get()
}
