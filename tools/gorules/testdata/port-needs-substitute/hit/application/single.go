package application

type Single interface{ Work() }

type single struct{}

func (single) Work() {}
