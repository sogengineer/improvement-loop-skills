//declscope:core

// WHY: pulls は本文の目印の決まりで、作る途中の状態を持たないので、動画作りは分ける
package videomake

import "slices"

// WHY: 空の字と0は「おまかせ」。raw は注文の全部で、照らさない欄も1字も変えずに渡す
type Order struct {
	raw                       []byte
	title, speaker, voiceName string
	speed                     float64
	open                      []string
}

func NewOrder(raw []byte, title, speaker, voiceName string, speed float64, open []string) Order {
	return Order{raw: slices.Clone(raw), title: title, speaker: speaker, voiceName: voiceName, speed: speed, open: slices.Clone(open)}
}

func (o Order) Raw() []byte { return slices.Clone(o.raw) }

// WHY: 長さは注文の欄に無いので、いつも決めたことに要る
func (o Order) delegated() []string {
	fields := append(slices.Clone(o.open), "length")
	if o.title == "" {
		fields = append(fields, "title")
	}
	if o.speaker == "" {
		fields = append(fields, "voice")
	}
	if o.speed == 0 {
		fields = append(fields, "speed")
	}
	return fields
}
