package datapack

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestArmNPCs checks an NPC's right hand as the server resolves it
// (npc/hostile_held.go resolveHeld, hostile_attack.go WeaponReuseDelay):
// a bow in rHand gives its reuse, a dual sword or dual fists the dual
// swing (hostile_attack.go AttackType); another weapon, an armor or etc
// item, an unknown id or an empty hand give neither.
func TestArmNPCs(t *testing.T) {
	items := map[int32]Item{
		14:  {ID: 14, Type: "Weapon", BodyPart: "lrhand", Kind: "BOW", Reuse: 1500 * time.Millisecond},
		282: {ID: 282, Type: "Weapon", BodyPart: "lrhand", Kind: "BOW", Reuse: 820 * time.Millisecond},
		2:   {ID: 2, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Reuse: 0},
		7:   {ID: 7, Type: "Weapon", BodyPart: "rhand", Kind: "BLUNT", Reuse: 500 * time.Millisecond},
		17:  {ID: 17, Type: "EtcItem", Kind: "ARROW"},
		20:  {ID: 20, Type: "Armor", BodyPart: "lhand", Kind: "SHIELD", Reuse: 900 * time.Millisecond},
		52:  {ID: 52, Type: "Weapon", BodyPart: "lrhand", Kind: "DUAL"},
		262: {ID: 262, Type: "Weapon", BodyPart: "lrhand", Kind: "DUALFIST"},
	}
	for _, tt := range []struct {
		name  string
		hand  string
		id    int32
		reuse time.Duration
		dual  bool
	}{
		{"bow", `<set name="rHand" val="14"/>`, 14, 1500 * time.Millisecond, false},
		{"fast bow", `<set name="rHand" val="282"/>`, 282, 820 * time.Millisecond, false},
		{"sword", `<set name="rHand" val="2"/>`, 2, 0, false},
		{"weapon with a reuse, not a bow", `<set name="rHand" val="7"/>`, 7, 0, false},
		{"dual swords", `<set name="rHand" val="52"/>`, 52, 0, true},
		{"dual fists", `<set name="rHand" val="262"/>`, 262, 0, true},
		{"arrows", `<set name="rHand" val="17"/>`, 17, 0, false},
		{"armor", `<set name="rHand" val="20"/>`, 20, 0, false},
		{"unknown item", `<set name="rHand" val="99999"/>`, 99999, 0, false},
		{"unarmed", ``, 0, 0, false},
		{"zero", `<set name="rHand" val="0"/>`, 0, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			body := `<list><npc id="1" name="x" type="Monster">` + tt.hand + `</npc></list>`
			if err := os.WriteFile(filepath.Join(dir, "a.xml"), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			npcs, err := LoadNPCs(dir)
			if err != nil {
				t.Fatalf("LoadNPCs: %v", err)
			}
			if got := npcs[1].RightHand; got != tt.id {
				t.Errorf("RightHand = %d, want %d", got, tt.id)
			}
			if got := npcs[1].Combat.BowReuse; got != 0 {
				t.Errorf("BowReuse before armNPCs = %v, want 0", got)
			}
			armNPCs(npcs, items)
			if got := npcs[1].Combat.BowReuse; got != tt.reuse {
				t.Errorf("BowReuse = %v, want %v", got, tt.reuse)
			}
			if got := npcs[1].Combat.Dual; got != tt.dual {
				t.Errorf("Dual = %v, want %v", got, tt.dual)
			}
		})
	}
}

// TestNPCRightHandOutOfRange checks that an rHand outside the int32 range
// fails the load instead of wrapping to another item id.
func TestNPCRightHandOutOfRange(t *testing.T) {
	dir := t.TempDir()
	body := `<list><npc id="1" name="x" type="Monster"><set name="rHand" val="4294967310"/></npc></list>`
	if err := os.WriteFile(filepath.Join(dir, "a.xml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadNPCs(dir); err == nil {
		t.Fatal("LoadNPCs accepted an rHand outside the int32 range")
	}
}
