package botclient

import (
	"strings"
	"testing"
)

// TestBodySlotName checks that every body part mask the server can send in
// ItemList (model/item/item.go Slot) has a name of its own, and that an
// unknown mask still shows as its value.
func TestBodySlotName(t *testing.T) {
	tests := []struct {
		mask int32
		want string
	}{
		{0x0000, "none"},
		{0x0001, "underwear"},
		{0x0002, "right earring"},
		{0x0004, "left earring"},
		{0x0006, "earring"},
		{0x0008, "necklace"},
		{0x0010, "right ring"},
		{0x0020, "left ring"},
		{0x0030, "ring"},
		{0x0040, "head"},
		{0x0080, "weapon"},
		{0x0100, "shield"},
		{0x0200, "gloves"},
		{0x0400, "chest"},
		{0x0800, "legs"},
		{0x0c00, "chest and legs"},
		{0x1000, "feet"},
		{0x2000, "back"},
		{0x4000, "two-handed weapon"},
		{0x8000, "full armor"},
		{0x010000, "face"},
		{0x020000, "full dress"},
		{0x040000, "hair"},
		{0x080000, "hair and face"},
		{-100, "wolf"},
		{-101, "hatchling"},
		{-102, "strider"},
		{-103, "baby pet"},
		{0x100000, "slot 0x100000"},
	}
	seen := map[string]int32{}
	for _, tc := range tests {
		got := BodySlotName(tc.mask)
		if got != tc.want {
			t.Errorf("BodySlotName(%#x) = %q, want %q", tc.mask, got, tc.want)
		}
		if strings.HasPrefix(tc.want, "slot ") {
			continue
		}
		if prev, dup := seen[got]; dup {
			t.Errorf("masks %#x and %#x share the name %q", prev, tc.mask, got)
		}
		seen[got] = tc.mask
	}
	if len(bodySlotNames) != len(seen) {
		t.Errorf("%d masks named, %d in the server's list", len(bodySlotNames), len(seen))
	}
}
