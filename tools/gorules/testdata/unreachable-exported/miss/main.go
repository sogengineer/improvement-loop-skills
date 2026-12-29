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

type wrapped struct{ cause error }

func (w *wrapped) Error() string { return "wrapped" }

func (w *wrapped) Unwrap() error { return w.cause }

func main() {
	_ = &wrapped{}
	var s Shape = Square{Side: 1}
	_ = s.Area()
	_ = Used().Seen
}
