package sample

type Row struct {
	Hyphen int `json:"stage-card"`
	Yaml   int `yaml:"stage"`
	Dotted int `json:"card.id"`
	Digit  int `json:"Stage2"`
	Skip   int `json:"-"`
}

type Cores struct{}
