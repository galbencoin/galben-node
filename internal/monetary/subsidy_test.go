package monetary

import (
	"math"
	"testing"
)

func TestSubsidy(t *testing.T) {
	for h, want := range map[uint64]string{0: "0.00000000", 1: "10.00000000", 105119: "10.00000000", 105120: "9.00000000", 12 * 105120: "2.82429536", 21 * 105120: "1.09418989", 22 * 105120: "1.00000000", math.MaxUint64: "1.00000000"} {
		got, err := BaseSubsidy(h)
		if err != nil || got.String() != want {
			t.Fatal(h, got, err)
		}
	}
	if got, err := BlockSubsidy(2016, nil); err != nil || got.String() != "10.00000000" {
		t.Fatal(got, err)
	}
	if _, err := BlockSubsidy(2017, nil); err == nil {
		t.Fatal("missing history")
	}
	fees := make([]Amount, 2016)
	for i := range fees {
		fees[i] = Amount{15: 3}
		if i < 1008 {
			fees[i][15] = 6
		}
	}
	if got, err := BlockSubsidy(2017, fees); err != nil || got.String() != "9.99999998" || fees[0][15] != 6 {
		t.Fatal(got, err)
	}
	for i := range fees {
		fees[i], _ = ParseGLB("0.04")
	}
	if got, err := BlockSubsidy(2017, fees); err != nil || got.String() != "9.98000000" {
		t.Fatal(got, err)
	}
	for i := range fees {
		fees[i], _ = ParseGLB(maxGLB)
	}
	if got, err := BlockSubsidy(2017, fees); err != nil || got.String() != "5.00000000" {
		t.Fatal(got, err)
	}
	if got, err := BlockSubsidy(2312640, fees); err != nil || got.String() != "1.00000000" {
		t.Fatal(got, err)
	}
}
