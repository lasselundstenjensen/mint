package shop

import (
	"testing"
	"time"
)

var noon = time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)

func TestConfirm(t *testing.T) {
	holds := NewHolds(NewStock(map[string]int{"pen": 3}))
	number, ok := holds.Hold("pen", 2, noon)
	if !ok || !holds.Confirm(number, noon.Add(time.Minute)) {
		t.Fatal("the pens were not sold")
	}
	if holds.Confirm(number, noon.Add(time.Minute)) {
		t.Error("the pens were sold twice")
	}
	if got := holds.Available("pen", noon.Add(time.Hour)); got != 1 {
		t.Errorf("%d pens left, want 1", got)
	}
}

func TestCancel(t *testing.T) {
	holds := NewHolds(NewStock(map[string]int{"pen": 3}))
	number, _ := holds.Hold("pen", 2, noon)
	holds.Cancel(number)
	holds.Cancel(number)
	if got := holds.Available("pen", noon); got != 3 {
		t.Errorf("%d pens left, want 3", got)
	}
}

func TestHoldRunsOut(t *testing.T) {
	holds := NewHolds(NewStock(map[string]int{"pen": 3}))
	number, _ := holds.Hold("pen", 3, noon)
	if _, ok := holds.Hold("pen", 1, noon.Add(14*time.Minute)); ok {
		t.Error("held a pen that somebody else is paying for")
	}
	if got := holds.Available("pen", noon.Add(15*time.Minute)); got != 3 {
		t.Errorf("%d pens left, want 3", got)
	}
	if holds.Confirm(number, noon.Add(16*time.Minute)) {
		t.Error("sold pens of a hold that ran out")
	}
}
