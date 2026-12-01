package botwire

import "testing"

// TestMultiSellListID checks the list wire id against the server's hash
// vectors (commons_core_test.go) and the list names of docs/multisell.md.
func TestMultiSellListID(t *testing.T) {
	tests := []struct {
		name string
		want int32
	}{
		{"", 0},
		{"a", 97},
		{"hello", 99162322},
		{"multisell/1.xml", 1568074198},
		{"日本語", 25921943},
		{"500", 52469},
		{"1001", 1507424},
		{"319463001", -1899248645},
		{"300974001", 1399408846},
		// U+1F600 is the surrogate pair D83D DE00: 31*0xD83D + 0xDE00.
		{"\U0001F600", 1772899},
	}
	for _, tt := range tests {
		if got := MultiSellListID(tt.name); got != tt.want {
			t.Errorf("MultiSellListID(%q) = %d, want %d", tt.name, got, tt.want)
		}
	}
}
