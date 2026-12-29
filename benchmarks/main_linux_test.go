package main

import "testing"

func TestSummary(t *testing.T) {
	rows := []sample{{WallMS: 4, UserMS: 2, PeakKiB: 6}, {WallMS: 2, SystemMS: 1, PeakKiB: 4}}
	r := summarize(rows)
	if r.MedianMS != 3 || r.P95MS != 4 || r.MeanMS != 3 || r.CorePercent != 50 || r.OpsPerSec != 1000.0/3 {
		t.Fatal(r)
	}
	for i := 3; i <= 21; i++ {
		rows = append(rows, sample{WallMS: float64(i + 2)})
	}
	if summarize(rows).P95MS != 22 {
		t.Fatal("nearest rank P95")
	}
}
