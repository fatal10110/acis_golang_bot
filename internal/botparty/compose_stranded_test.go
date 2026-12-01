package botparty

import (
	"reflect"
	"testing"
)

// stranded is c stranded (#946): no spot of its level in walking reach, no trip its adena pays.
func stranded(c Candidate) Candidate {
	c.Stranded = true
	return c
}

// TestPlanStranded checks grouping carries a stranded bot first (#946): a group whose leader is
// above it takes it before a nearer Support or healerless Damage candidate, as far as MaxSpread
// (5) below every member; one at or above the leader's level, or past MaxSpread, is taken as any
// other; a stranded healer below the farmer is its healer before a nearer one; a stranded farmer
// leads none, but is carried as a third member.
func TestPlanStranded(t *testing.T) {
	tests := []struct {
		name string
		cs   []Candidate
		want map[string][]string
	}{
		{
			name: "stranded support 5 below the leader before a nearer support",
			cs:   []Candidate{farmer("F", 9, 0), healer("H", 8, 100), support("S", 8, 50), stranded(support("Str", 4, 900))},
			want: map[string][]string{"F": {"H", "Str"}},
		},
		{
			name: "stranded farmer before a nearer healerless farmer",
			cs:   []Candidate{farmer("F", 9, 0), healer("H", 8, 100), farmer("G", 8, 50), stranded(farmer("Str", 5, 900))},
			want: map[string][]string{"F": {"H", "Str"}},
		},
		{
			name: "stranded 6 below the leader: past MaxSpread",
			cs:   []Candidate{farmer("F", 10, 0), healer("H", 9, 100), support("S", 9, 50), stranded(support("Str", 4, 900))},
			want: map[string][]string{"F": {"H", "S"}},
		},
		{
			name: "stranded 4 below but 6 below its healer: past MaxSpread",
			cs:   []Candidate{farmer("F", 9, 0), healer("H", 11, 100), support("S", 9, 50), stranded(support("Str", 5, 900))},
			want: map[string][]string{"F": {"H", "S"}},
		},
		{
			name: "stranded at the leader's level: nearest first",
			cs:   []Candidate{farmer("F", 9, 0), healer("H", 8, 100), support("S", 8, 50), stranded(support("Str", 9, 900))},
			want: map[string][]string{"F": {"H", "S"}},
		},
		{
			name: "stranded healer below the farmer before a nearer healer",
			cs:   []Candidate{farmer("F", 12, 0), healer("H", 11, 50), stranded(healer("Str", 8, 900))},
			want: map[string][]string{"F": {"Str", "H"}},
		},
		{
			name: "stranded farmer leads none",
			cs:   []Candidate{stranded(farmer("F", 9, 0)), healer("H", 8, 100)},
			want: map[string][]string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := DefaultPolicy()
			if p.Band != 3 || p.MaxSpread != 5 {
				t.Fatalf("Band %d MaxSpread %d, want 3 and 5", p.Band, p.MaxSpread)
			}
			got, _ := formed(tt.cs, p)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("parties %v, want %v", got, tt.want)
			}
		})
	}
}
