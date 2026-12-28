package main

import "fmt"

type Record struct {
	Name string `json:"name"`
	Seen int
}

type Shape interface{ Area() int }

type Square struct{ Side int }

func (s Square) Area() int { return s.Side * s.Side }

func (s Square) String() string { return fmt.Sprint(s.Side) }

func Used() Record { return Record{Seen: 1} }

func main() {
	var s Shape = Square{Side: 1}
	_ = s.Area()
	_ = Used().Seen
}
