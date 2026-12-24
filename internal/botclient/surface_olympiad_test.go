package botclient

import "testing"

// TestOlympiadSurface holds the exported name to the unexported one it stands for.
func TestOlympiadSurface(t *testing.T) {
	for _, id := range []int32{0, 10, 15, 16, 97, 88, 112, -1, 9999} {
		if ClassTier(id) != classTier(id) {
			t.Errorf("ClassTier(%d) = %d, classTier = %d", id, ClassTier(id), classTier(id))
		}
	}
}
