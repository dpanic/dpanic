package main

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

// year builds 53 full weeks that start on a Sunday, with count set per day.
func year(count func(i int) int) []week {
	start := time.Date(2025, time.December, 21, 0, 0, 0, 0, time.UTC)
	weeks := make([]week, 53)
	for i := range 53 * 7 {
		d := day{Date: start.AddDate(0, 0, i).Format(time.DateOnly), Weekday: i % 7, Count: count(i)}
		weeks[i/7].Days = append(weeks[i/7].Days, d)
	}
	return weeks
}

func TestDraw(t *testing.T) {
	tests := []struct {
		name  string
		weeks []week
		paths int
	}{
		{"a year without work is flat ground", year(func(int) int { return 0 }), 53 * 7},
		{"every busy day is a tower of three faces", year(func(i int) int { return i%2 + i%2*i }), 53*7 + 2*185},
		{"a first week that starts on Friday", append([]week{{Days: []day{{"2025-12-19", 5, 3}}}}, year(func(int) int { return 1 })...), 3 * (53*7 + 1)},
		{"a week without days", append([]week{{}}, year(func(int) int { return 0 })...), 53 * 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for name, th := range themes {
				svg := draw(tt.weeks, th)
				dec := xml.NewDecoder(strings.NewReader(svg))
				for {
					if _, err := dec.Token(); errors.Is(err, io.EOF) {
						break
					} else if err != nil {
						t.Fatalf("%s: broken XML: %v", name, err)
					}
				}
				if got := strings.Count(svg, "<path "); got != tt.paths {
					t.Errorf("%s: %d faces, want %d", name, got, tt.paths)
				}
				if strings.Contains(svg, "NaN") || strings.Contains(svg, "Inf") {
					t.Errorf("%s: a coordinate is not a number", name)
				}
			}
		})
	}
}

func TestTowerHeight(t *testing.T) {
	if h, _ := towerHeight(0, 10); h != 0 {
		t.Errorf("a day without work has height %v, want 0", h)
	}
	if h, share := towerHeight(10, 10); h != maxHeight || share != 1 {
		t.Errorf("the busiest day has height %v and share %v, want %v and 1", h, share, maxHeight)
	}
}
