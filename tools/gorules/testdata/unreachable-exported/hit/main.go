package main

type Orphan struct{ Dead int }

func OnlyTested() int { return 1 }

type Holder struct{ Used int }

func main() { _ = Holder{Used: 1} }
