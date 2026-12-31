//declscope:core

package videomake

import (
	"slices"
	"testing"
)

func fixed() Order {
	return NewOrder([]byte("fixed"), "一覧の読みが速くなりました", "3", "声A", 1.1, nil)
}

func allOpen() Order {
	return NewOrder([]byte("open"), "", "", "", 0, []string{"audience.who", "audience.knows", "message", "include", "example"})
}

func TestDelegatedNamesEveryOpenFieldAndTheLength(t *testing.T) {
	if got := fixed().delegated(); !slices.Equal(got, []string{"length"}) {
		t.Errorf("全部決めた注文: %v", got)
	}
	want := []string{"audience.who", "audience.knows", "message", "include", "example", "length", "title", "voice", "speed"}
	if got := allOpen().delegated(); !slices.Equal(got, want) {
		t.Errorf("全部おまかせの注文: %v", got)
	}
}

// WHY: 呼んだ側が後で書き替えても、照らす注文は変わらない
func TestAnOrderCannotBeChangedFromOutside(t *testing.T) {
	raw, open := []byte("raw"), []string{"message"}
	order := NewOrder(raw, "", "", "", 0, open)
	raw[0], open[0] = 'x', "x"
	order.Raw()[0] = 'y'
	if string(order.Raw()) != "raw" || order.delegated()[0] != "message" {
		t.Errorf("注文が変わった: %s %v", order.Raw(), order.delegated())
	}
}
