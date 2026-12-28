package cli

import (
	f "fmt"
	"log"
	o "os"
)

func AliasOut(v int) {
	f.Println(v)
	_ = o.Stdout
	log.Print(v)
	o.Exit(1)
}
