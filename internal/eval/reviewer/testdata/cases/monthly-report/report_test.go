package shop

import (
	"slices"
	"testing"
	"time"
)

func TestReport(t *testing.T) {
	at := func(text string) time.Time {
		t.Helper()
		got, err := time.Parse(time.RFC3339, text)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	orders := []Order{
		{Cart{{"pen", 150, 2}, {"book", 1900, 1}}, at("2026-07-10T09:00:00Z"), false},
		{Cart{{"ink", 300, 1}}, at("2026-06-30T22:30:00Z"), false},  // 00:30 on July 1
		{Cart{{"pad", 500, 1}}, at("2026-07-31T22:30:00Z"), false},  // 00:30 on August 1
		{Cart{{"book", 1900, 3}}, at("2026-07-12T09:00:00Z"), true}, // cancelled
	}
	got, err := Report(orders, 2026, time.July)
	want := []Line{{"book", 1, 1900, 76}, {"ink", 1, 300, 12}, {"pen", 2, 300, 12}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("report %v (%v), want %v", got, err, want)
	}
}

func TestReportOfNothing(t *testing.T) {
	if got, err := Report(nil, 2026, time.July); err != nil || len(got) != 0 {
		t.Errorf("report %v (%v), want none", got, err)
	}
}
