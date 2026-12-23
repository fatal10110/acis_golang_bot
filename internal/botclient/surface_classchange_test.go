package botclient

import "testing"

// TestTransferTierExport holds the export to the present brain's tiers: a base class
// takes its first transfer from level 20, a first profession its second from 40,
// any other class its third from 76.
func TestTransferTierExport(t *testing.T) {
	tests := []struct {
		name  string
		class int32
		level int32
		cmd   string
	}{
		{"human fighter", 0, 20, "1stClass"},
		{"human mystic", 10, 20, "1stClass"},
		{"warrior", 1, 40, "2ndClass"},
		{"artisan", 56, 40, "2ndClass"},
		{"gladiator", 2, 76, "3rdClass"},
		{"duelist", 88, 76, "3rdClass"},
	}
	for _, tc := range tests {
		level, cmd := TransferTier(tc.class)
		if wl, wc := transferTier(tc.class); level != wl || cmd != wc {
			t.Errorf("%s: TransferTier = %d %q, transferTier = %d %q", tc.name, level, cmd, wl, wc)
		}
		if level != tc.level || cmd != tc.cmd {
			t.Errorf("%s: tier = %d %q, want %d %q", tc.name, level, cmd, tc.level, tc.cmd)
		}
	}
}
