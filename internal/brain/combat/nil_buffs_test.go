package combat

import "testing"

// TestNilBuffsExports holds the three exports the rebuff row reads to their off
// answers: a nil Combat holds no party skill back and affords no cast, and a
// target is caster-centred as the server's handlers say.
func TestNilBuffsExports(t *testing.T) {
	var c *Combat
	if c.PartySkillHeld(t0) || c.Affords(1) {
		t.Error("a nil Combat holds a party skill or affords a cast")
	}
	for target, want := range map[string]bool{"SELF": true, "PARTY": true, "ALLY": true, "CLAN": true, "ONE": false, "PARTY_MEMBER": false, "": false} {
		if got := CasterCentered(target); got != want {
			t.Errorf("CasterCentered(%q) = %v, want %v", target, got, want)
		}
	}
}
