package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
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

// TestSurfaceGearItem reads a gear template through its accessors, the way
// the reported profile reads the weapon it models.
func TestSurfaceGearItem(t *testing.T) {
	tmpl := datapack.Item{ID: 7, Price: 10}
	m := &TravelMap{gear: map[int32]GearItem{7: {part: partRHand, kind: "SWORD", grade: 2, tmpl: tmpl}}}
	g, ok := m.Gear()[7]
	if !ok || g.Part() != partRHand || g.Kind() != "SWORD" || g.Grade() != 2 || g.Tmpl().ID != 7 {
		t.Errorf("Gear()[7] = %+v, %v", g, ok)
	}
}

// TestSurfaceWornPutEquipped checks that a Worn filled item by item holds
// the first equipped piece of each slot by object id, whatever the order,
// and ignores a piece that is carried only.
func TestSurfaceWornPutEquipped(t *testing.T) {
	bag := []Item{
		{ObjectID: 30, TemplateID: 3, BodySlot: partRHand, Equipped: true},
		{ObjectID: 20, TemplateID: 2, BodySlot: partRHand, Equipped: true},
		{ObjectID: 10, TemplateID: 1, BodySlot: partRHand},
		{ObjectID: 40, TemplateID: 4, BodySlot: partChest, Equipped: true},
		{ObjectID: 50, TemplateID: 5, BodySlot: partLHand, Equipped: true},
		{ObjectID: 60, TemplateID: 6, BodySlot: 0, Equipped: true},
	}
	var w Worn
	for _, it := range bag {
		w.PutEquipped(it)
	}
	if got := w.Weapon().TemplateID; got != 2 {
		t.Errorf("Weapon = %d, want 2 (the lowest object id equipped)", got)
	}
	if got := w.Body().TemplateID; got != 4 {
		t.Errorf("Body = %d, want 4", got)
	}
	if got := w.Shield().TemplateID; got != 5 {
		t.Errorf("Shield = %d, want 5", got)
	}
}

// TestSurfaceSpotPoints checks the kept spot points as a package outside
// would use them: an answer put for a hierarchy is read back for it with its
// point, and is no answer for another hierarchy or another key.
func TestSurfaceSpotPoints(t *testing.T) {
	var s SpotPoints
	h1, h2 := &nav.Hierarchy{}, &nav.Hierarchy{}
	k := SpotPointKey{Spot: 3, SCC: 9}
	if _, ok := s.Get(h1, k); ok {
		t.Fatal("an empty table answers")
	}
	s.Put(h1, k, NewSpotPointHit(Point{X: 1, Y: 2, Z: 3}, nav.Member{}, true))
	hit, ok := s.Get(h1, k)
	if !ok || !hit.OK() || hit.Point() != (Point{X: 1, Y: 2, Z: 3}) {
		t.Errorf("Get = %+v, %v; want the point put", hit, ok)
	}
	if _, ok := s.Get(h2, k); ok {
		t.Error("another hierarchy is answered")
	}
	if _, ok := s.Get(h1, SpotPointKey{Spot: 3, SCC: 8}); ok {
		t.Error("another key is answered")
	}
	s.Put(h1, SpotPointKey{Spot: 4, SCC: 9}, NewSpotPointHit(Point{}, nav.Member{}, false))
	if hit, ok := s.Get(h1, SpotPointKey{Spot: 4, SCC: 9}); !ok || hit.OK() {
		t.Errorf("a kept miss reads as %+v, %v; want kept, not ok", hit, ok)
	}
}

// TestSurfaceKits checks that the kit lookups the buff mates read are
// callable from outside: a profession with a row answers with its own row,
// and a line's table holds its base classes.
func TestSurfaceKits(t *testing.T) {
	for id := range ProfessionKits {
		if _, row, ok := ProfessionKit(id); !ok || row != id {
			t.Errorf("ProfessionKit(%d) row = %d, %v; want its own row", id, row, ok)
		}
		break
	}
	if len(LineKits) == 0 {
		t.Error("LineKits is empty")
	}
}
