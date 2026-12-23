package partybuffer

import (
	"cmp"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// town is the town of the tests: the circle of 1000 around X 9000.
func town(at Point) (Point, bool) {
	t := Point{X: 9000}
	return t, dist2(at, t) <= 1000*1000
}

// TestMysticKit holds the fixture to its claim: a level 20 Human Mystic puts
// Might and Shield on members, a level 1 one nothing, a fighter nothing.
func TestMysticKit(t *testing.T) {
	var ids []int32
	for _, bf := range view.ClassBuffs(mystic, 20) {
		ids = append(ids, bf.Skill)
	}
	if !slices.Equal(ids, []int32{might, shield}) {
		t.Fatalf("a level 20 Human Mystic buffs members with %v, want Might and Shield", ids)
	}
	if got := view.ClassBuffs(0, 20); len(got) != 0 {
		t.Fatalf("a human fighter buffs members with %v", got)
	}
}

// TestStays: a buffer join member of its bot party holds the errands marked stays
// while it and its leader are out of town; in town, leading, with no member buff,
// on an errand already, with the leader in town or with no party to tell the
// town (no TownOf hook), it does not (#949, item 1).
func TestStays(t *testing.T) {
	tests := []struct {
		name string
		edit func(r *rig)
		want bool
	}{
		{name: "out of town with its leader", want: true},
		{name: "a leader never seen or reported", edit: func(r *rig) { delete(r.w.Objects, abelID) }, want: true},
		{name: "the bot in town", edit: func(r *rig) {
			r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 9000}, Fast: true}, t0)
		}},
		{name: "the leader in town", edit: func(r *rig) {
			r.w.Apply(botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: Point{X: 8500}}, t0)
		}},
		{name: "the leader reported in town", edit: func(r *rig) {
			delete(r.w.Objects, abelID)
			r.w.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: abelID, Pos: Point{X: 8500}}}}, at(time.Second))
		}},
		{name: "no member buff", edit: func(r *rig) { r.kit.Buffs = []botclient.Buff{{Skill: selfOnly, Self: true}} }},
		{name: "an errand under way", edit: func(r *rig) { r.errand = true }},
		{name: "leading", edit: func(r *rig) {
			r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandLead, Arg: "Abel Beth"})
			r.w.Apply(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{row(abelID, "Abel", mystic), row(bethID, "Beth", mystic)}}, t0)
		}},
		{name: "a player's party", edit: func(r *rig) { r.cfg.Link().SetParty(botclient.Command{}) }},
		{name: "no party feature to tell the town", edit: func(r *rig) { r.f.hooks.TownOf = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, kitBuffs()...)
			r.f.hooks.TownOf = town
			r.party()
			if tt.edit != nil {
				tt.edit(r)
			}
			if got := r.f.Stays(at(time.Second)); got != tt.want {
				t.Fatalf("Stays = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestSlotBuffsDue lists the (member, skill) pairs a buffer of the slot owes its
// party: the buffs of a living buffer member's class due on the bot or on a
// living member of the slot, and none for a slot that names no buffer.
func TestSlotBuffsDue(t *testing.T) {
	slot := botclient.Command{Kind: botclient.CommandJoin, Arg: "Abel Beth"}
	tests := []struct {
		name string
		edit func(r *rig)
		slot botclient.Command
		want []Key
	}{
		{name: "all buffed", slot: slot},
		{name: "a member stripped", slot: slot, edit: func(r *rig) { r.spelled(bethID, t0) }, want: []Key{{bethID, shield}, {bethID, might}}},
		{name: "the bot stripped", slot: slot, edit: func(r *rig) {
			r.w.Apply(botclient.AbnormalStatusUpdate{Effects: effects(shield)}, t0)
		}, want: []Key{{selfID, might}}},
		{name: "a member the slot does not name", slot: botclient.Command{Kind: botclient.CommandJoin, Arg: "Abel"}, edit: func(r *rig) { r.spelled(bethID, t0) }},
		{name: "no buffer in the slot", slot: slot, edit: func(r *rig) {
			r.w.Apply(botclient.PartySmallWindowAll{LeaderID: abelID, Members: []botclient.PartyMember{row(abelID, "Abel", 0), row(bethID, "Beth", 0)}}, t0)
			r.spelled(bethID, t0)
		}},
		{name: "the only buffer is dead", slot: slot, edit: func(r *rig) {
			r.spelled(bethID, t0)
			r.w.Apply(botclient.PartySmallWindowUpdate{Member: botclient.PartyMember{ObjectID: abelID, Name: "Abel", HP: 0, MaxHP: 100}}, t0)
			r.w.Apply(botclient.PartySmallWindowUpdate{Member: botclient.PartyMember{ObjectID: bethID, Name: "Beth", HP: 0, MaxHP: 100}}, t0)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, kitBuffs()...)
			r.party()
			if tt.edit != nil {
				tt.edit(r)
			}
			got := r.f.SlotBuffsDue(tt.slot, at(time.Second))
			slices.SortFunc(got, func(a, b Key) int { return cmp.Or(cmp.Compare(a.Target, b.Target), cmp.Compare(a.Skill, b.Skill)) })
			if !slices.Equal(got, tt.want) {
				t.Fatalf("SlotBuffsDue = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestBuffHold: each due pair holds the party's fresh pulls for GatherWait from
// when it fell due, on a clock of its own; a pair no longer due loses it, so a
// later strip holds again, and a pair that never lands ends only its own hold.
func TestBuffHold(t *testing.T) {
	r := newRig(t, nil, kitBuffs()...)
	var since map[Key]time.Time
	a, b := Key{bethID, might}, Key{bethID, shield}
	steps := []struct {
		d    time.Duration
		due  []Key
		want bool
	}{
		{0, nil, false},
		{time.Second, []Key{a}, true},
		{59 * time.Second, []Key{a}, true},
		{62 * time.Second, []Key{a}, false},
		// A second pair fell due at 63 s: its own minute, the first still spent.
		{63 * time.Second, []Key{a, b}, true},
		{125 * time.Second, []Key{a, b}, false},
		// Rebuffed, then stripped again: a fresh minute.
		{126 * time.Second, nil, false},
		{127 * time.Second, []Key{a}, true},
	}
	for _, s := range steps {
		if got := r.f.BuffHold(s.due, &since, at(s.d)); got != s.want {
			t.Fatalf("at %v with %v due: BuffHold = %v, want %v", s.d, s.due, got, s.want)
		}
	}
	if len(since) != 1 {
		t.Fatalf("clocks kept = %v, want the one pair due", since)
	}
}

// TestMateAt: a member in sight is where it stands, else where the party window
// last reported it, else nowhere.
func TestMateAt(t *testing.T) {
	r := newRig(t, nil, kitBuffs()...)
	r.party()
	now := at(time.Second)
	if at, seen, ok := r.f.MateAt(abelID, now); !ok || !seen || at.X != 200 {
		t.Errorf("MateAt(Abel) = %v %v %v, want seen at 200", at, seen, ok)
	}
	if at, seen, ok := r.f.MateAt(bethID, now); !ok || seen || at.X != 1800 {
		t.Errorf("MateAt(Beth) = %v %v %v, want reported at 1800", at, seen, ok)
	}
	if _, _, ok := r.f.MateAt(coleID, now); ok {
		t.Error("MateAt of a stranger is known")
	}
}
