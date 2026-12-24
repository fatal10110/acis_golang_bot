package main

import (
	"fmt"
	"testing"
)

// groupLog builds a log of nine bots acc1..acc9 (character Char1..Char9,
// acc9 has none) with the given join orders: bot -> leader characters.
func groupLog(joins map[string][]string) *runLog {
	l := &runLog{
		Accounts:  map[string]*account{},
		Character: map[string]string{},
		Joins:     map[string]map[string]int{},
	}
	for i := 1; i <= 9; i++ {
		name := fmt.Sprintf("acc%d", i)
		l.Accounts[name] = &account{Seconds: 3600, Deaths: int64(i), Exp: 100, Adena: 10}
		if i < 9 {
			l.Character[name] = fmt.Sprintf("Char%d", i)
		}
	}
	for a, leaders := range joins {
		l.Joins[a] = map[string]int{}
		for _, c := range leaders {
			l.Joins[a][c]++
		}
	}
	return l
}

func TestPartyGroups(t *testing.T) {
	tests := []struct {
		name  string
		joins map[string][]string
		// together lists the accounts that must share a group, apart those
		// that must not.
		together [][]string
		apart    [][2]string
	}{
		{
			name:     "followers join their leader's group",
			joins:    map[string][]string{"acc2": {"Char1"}, "acc3": {"Char1"}},
			together: [][]string{{"acc1", "acc2", "acc3"}},
			apart:    [][2]string{{"acc1", "acc4"}, {"acc4", "acc5"}},
		},
		{
			name:     "the most frequent leader wins",
			joins:    map[string][]string{"acc2": {"Char1", "Char3", "Char1"}},
			together: [][]string{{"acc1", "acc2"}},
			apart:    [][2]string{{"acc2", "acc3"}},
		},
		{
			name:     "a tie goes to the name that sorts first",
			joins:    map[string][]string{"acc2": {"Char4", "Char3"}},
			together: [][]string{{"acc2", "acc3"}},
			apart:    [][2]string{{"acc2", "acc4"}},
		},
		{
			name:  "a leader that joins another keeps its own followers",
			joins: map[string][]string{"acc1": {"Char2"}, "acc3": {"Char1"}, "acc4": {"Char1"}},
			// acc1 leads acc3 and acc4, and acc2 leads acc1: the stars do
			// not chain into one group.
			together: [][]string{{"acc1", "acc3", "acc4"}},
			apart:    [][2]string{{"acc1", "acc2"}},
		},
		{
			name:     "followers of a leader that no line ties to an account",
			joins:    map[string][]string{"acc2": {"CharZ"}, "acc3": {"CharZ"}},
			together: [][]string{{"acc2", "acc3"}},
			apart:    [][2]string{{"acc2", "acc9"}, {"acc3", "acc4"}},
		},
		{
			name:  "ordered to join itself",
			joins: map[string][]string{"acc2": {"Char2"}},
			apart: [][2]string{{"acc2", "acc3"}},
		},
		{
			name:  "no orders at all",
			joins: nil,
			apart: [][2]string{{"acc1", "acc2"}, {"acc8", "acc9"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := partyGroups(groupLog(tt.joins))
			if len(g) != 9 {
				t.Fatalf("%d accounts grouped, want 9", len(g))
			}
			for _, set := range tt.together {
				for _, a := range set[1:] {
					if g[a] != g[set[0]] {
						t.Errorf("%s and %s are in different groups", set[0], a)
					}
				}
			}
			for _, p := range tt.apart {
				if g[p[0]] == g[p[1]] {
					t.Errorf("%s and %s share a group", p[0], p[1])
				}
			}
		})
	}
}

func TestUnits(t *testing.T) {
	l := groupLog(map[string][]string{"acc2": {"Char1"}, "acc3": {"Char1"}})
	bots := botUnits(l)
	if len(bots) != 9 {
		t.Fatalf("bot units = %d, want 9", len(bots))
	}
	parties := partyUnits(l)
	if len(parties) != 7 { // acc1+acc2+acc3, and six single bots
		t.Fatalf("party units = %d, want 7", len(parties))
	}
	var bigDeaths float64
	var sumB, sumP float64
	for _, u := range bots {
		sumB += u.Deaths
	}
	for _, u := range parties {
		sumP += u.Deaths
		if u.Bots == 3 {
			bigDeaths = u.Deaths
			if u.Hours != 3 {
				t.Errorf("group hours = %v, want 3", u.Hours)
			}
		}
	}
	if bigDeaths != 1+2+3 || sumB != sumP || sumB != 45 {
		t.Errorf("group deaths = %v, totals %v and %v; want 6, 45 and 45", bigDeaths, sumB, sumP)
	}
}
