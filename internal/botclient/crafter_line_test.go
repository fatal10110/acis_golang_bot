package botclient

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestCrafterLine checks CrafterLine is the line crafterLine builds, the
// Dwarven Fighter to the Warsmith, and the Warsmith's third profession, each
// class a child of the one before it (#846).
func TestCrafterLine(t *testing.T) {
	line := CrafterLine()
	if !slices.Equal(line, []int32{53, 56, 57, 118}) {
		t.Fatalf("CrafterLine = %v, want 53 56 57 118", line)
	}
	var p Persona
	crafterLine(&p)
	for i, c := range line[:len(line)-1] {
		if next, ok := p.ClassChange.Builds[c]; ok && next != line[i+1] {
			t.Fatalf("crafterLine builds %d from %d, CrafterLine has %d", next, c, line[i+1])
		}
	}
	for i, c := range line {
		base, ok := datapack.BaseClass(c)
		if !ok || base != DwarvenFighter.ID {
			t.Fatalf("class %d: base %d %v, want the Dwarven Fighter's line", c, base, ok)
		}
		if i == 0 {
			continue
		}
		if parent, ok := datapack.ParentClass(c); !ok || parent != line[i-1] {
			t.Fatalf("class %d: parent %d %v, want %d", c, parent, ok, line[i-1])
		}
	}
}
