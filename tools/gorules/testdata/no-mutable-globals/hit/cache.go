package sample

var cache = map[string]int{}

var counter int

func Put(k string, v int) {
	cache[k] = v
	counter++
}
