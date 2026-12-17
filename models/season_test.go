package models

import (
	"reflect"
	"testing"
)

func TestSeasonsWithDataRunFromTheFirstSeasonThroughTheCurrentOne(t *testing.T) {
	tests := []struct {
		name    string
		current int
		want    []int
	}{
		{name: "the configured season today", current: 2026, want: []int{2023, 2024, 2025, 2026}},
		{name: "a newly configured season joins the list", current: 2027, want: []int{2023, 2024, 2025, 2026, 2027}},
		{name: "the first season alone", current: 2023, want: []int{2023}},
		{name: "a season before any data has none", current: 2022, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SeasonsWithData(tt.current)
			if len(got) == 0 && len(tt.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("SeasonsWithData(%d) = %v, want %v", tt.current, got, tt.want)
			}
		})
	}
}

func TestIsSeasonWithDataAcceptsOnlyTheFirstSeasonThroughTheCurrentOne(t *testing.T) {
	tests := []struct {
		season int
		want   bool
	}{
		{season: 2022, want: false},
		{season: 2023, want: true},
		{season: 2026, want: true},
		{season: 2031, want: true},
		{season: 2032, want: false},
	}
	for _, tt := range tests {
		if got := IsSeasonWithData(tt.season, 2031); got != tt.want {
			t.Errorf("IsSeasonWithData(%d, current 2031) = %v, want %v", tt.season, got, tt.want)
		}
	}
}
