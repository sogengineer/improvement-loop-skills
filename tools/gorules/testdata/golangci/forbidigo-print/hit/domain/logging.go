package domain

import "log"

func Fail(v int) {
	log.Printf("%d", v)
	log.Fatalln(v)
	log.Panicf("%d", v)
}
