package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSurfaceValueAccessors reads the value types the hunter's features take
// from kept code through their accessors: what the reader of a field sees is
// what the table indexed.
func TestSurfaceValueAccessors(t *testing.T) {
	r := reagentTravel().ReagentOf(skillGreaterMight, 3)
	if r.Item() != spiritOre || r.Count() != 3 {
		t.Errorf("Reagent = (%d, %d), want (%d, 3)", r.Item(), r.Count(), spiritOre)
	}

	s, ok := BuiltinShots[1463]
	if !ok || s.Kind() != datapack.EtcSoulshot || s.Grade() != 1 || s.Beginner() {
		t.Errorf("BuiltinShots[1463] = %+v, want a D-grade soulshot", s)
	}
	if b := BuiltinShots[5789]; !b.Beginner() {
		t.Errorf("BuiltinShots[5789].Beginner() = false, want true")
	}

	d := ItemDrop{item: 57, each: 1.5, spoil: true}
	if d.Item() != 57 || d.Each() != 1.5 || !d.Spoil() {
		t.Errorf("ItemDrop accessors = (%d, %v, %v)", d.Item(), d.Each(), d.Spoil())
	}
	h := PotionHeal{total: 80, rate: 4}
	if h.Total() != 80 || h.Rate() != 4 {
		t.Errorf("PotionHeal accessors = (%v, %v)", h.Total(), h.Rate())
	}
}

// TestTravelIsDance checks the song and dance flag of a skill level, and
// that no travel map or no such skill is not one.
func TestTravelIsDance(t *testing.T) {
	m := &TravelMap{skills: map[datapack.SkillRef]datapack.Skill{
		{ID: 1, Level: 2}: {Dance: true},
		{ID: 3, Level: 1}: {},
	}}
	for _, tt := range []struct {
		skill, level int32
		want         bool
	}{
		{1, 2, true},
		{1, 1, false},
		{3, 1, false},
		{9, 1, false},
	} {
		if got := m.IsDance(tt.skill, tt.level); got != tt.want {
			t.Errorf("IsDance(%d, %d) = %v, want %v", tt.skill, tt.level, got, tt.want)
		}
	}
	var none *TravelMap
	if none.IsDance(1, 2) {
		t.Error("IsDance on a nil travel map is true")
	}
}

// TestChatLogAllowsRecord checks the exported pair of the whisper caps: a
// reply to a sender is recorded, and the same sender is refused until the
// per-sender gap passes.
func TestChatLogAllowsRecord(t *testing.T) {
	l := NewChatLog()
	p := &ChatPolicy{Total: 5, PerSender: time.Minute, Window: time.Hour}
	now := time.Unix(1000, 0)
	if !l.Allows(7, now, p) {
		t.Fatal("a first reply is refused")
	}
	l.Record(7, now, p)
	if l.Allows(7, now.Add(time.Second), p) {
		t.Error("the same sender is allowed again within the per-sender gap")
	}
	if !l.Allows(8, now.Add(time.Second), p) {
		t.Error("another sender is refused")
	}
	if !l.Allows(7, now.Add(time.Minute), p) {
		t.Error("the same sender is refused after the gap")
	}
}
