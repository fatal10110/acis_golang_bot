package botclient

import (
	"bytes"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	raiseScrollObj   = int32(0x30000737)
	blessedScrollObj = int32(0x30003936)
)

// TestRaiseScroll checks the scroll raise (#943): a member that knows no
// raise skill reads a Scroll of Resurrection it carries on a dead member
// in sight, out of combat, the corpse selected first, in any party; the
// Blessed one only without the plain one; a corpse out of cast range the
// same (the server walks the reader in); in combat only with nothing hitting
// the reader (#1277); not with a read in
// flight, not a corpse the server answered as already offered, never
// while it knows a raise skill.
func TestRaiseScroll(t *testing.T) {
	now := at(time.Second)
	for _, tt := range []struct {
		name   string
		skills []int32
		items  []Item
		setup  func(b *Brain)
		want   ActionKind // actHold: no match
		item   int32      // the scroll used, for actUseItem
		object int32
		hold   bool // matched with nothing to send
	}{
		{name: "selects the dead leader", items: []Item{raiseStack(2)}, want: ActSelect, object: pcID},
		{name: "selected: reads the scroll", items: []Item{raiseStack(2)}, setup: target(pcID), want: ActUseItem, item: scrollResurrection, object: pcID},
		{name: "only the Blessed one", items: []Item{blessedStack(1)}, setup: target(pcID), want: ActUseItem, item: scrollBlessedResurrection, object: pcID},
		{name: "the plain one first", items: []Item{blessedStack(1), raiseStack(1)}, setup: target(pcID), want: ActUseItem, item: scrollResurrection, object: pcID},
		{
			name: "out of cast range: reads it, the server walks", items: []Item{raiseStack(1)},
			setup: func(b *Brain) {
				b.world.Apply(StopMove{ObjectID: pcID, Pos: Point{X: 2000}}, t0)
				b.world.Target = pcID
			},
			want: ActUseItem, item: scrollResurrection, object: pcID,
		},
		{name: "a player's party without a slot", items: []Item{raiseStack(1)}, setup: func(b *Brain) { b.cfg.link = nil; b.world.Target = pcID }, want: ActUseItem, item: scrollResurrection, object: pcID},
		{name: "sitting: stands first", items: []Item{raiseStack(1)}, setup: func(b *Brain) { b.world.Self.Sitting = true }, want: ActSitStand},
		{name: "no scroll", items: nil},
		{name: "in combat, nothing hitting: breaks off", items: []Item{raiseStack(1)}, setup: func(b *Brain) { b.world.Self.InCombat = true }, want: ActSelect, object: pcID},
		{
			name: "in combat, hit now", items: []Item{raiseStack(1)},
			setup: func(b *Brain) { b.world.Self.InCombat = true; b.world.HitBy(npcID, 10, now) },
		},
		{
			name: "a read in flight", items: []Item{raiseStack(1)},
			setup: func(b *Brain) { b.castAt, b.castSkill, b.castObject = now, skillScrollResurrection, pcID }, hold: true,
		},
		{
			name: "a read refused: held", items: []Item{raiseStack(1)},
			setup: func(b *Brain) { b.world.HoldSkill(skillScrollResurrection, now.Add(castRefusedHold)) },
		},
		{
			name: "the leader already offered: the other member", items: []Item{raiseStack(1)},
			setup: func(b *Brain) {
				b.world.Apply(Die{ObjectID: rowPC2}, t0)
				b.raise.last = pcID
				b.raiseProposed(msgResAlreadyProposed, now)
				b.world.Target = rowPC2
			},
			want: ActUseItem, item: scrollResurrection, object: rowPC2,
		},
		{
			name: "the leader already offered", items: []Item{raiseStack(1)},
			setup: func(b *Brain) {
				b.raise.last = pcID
				b.raiseProposed(msgResAlreadyProposed, now.Add(-raiseProposedHold+time.Second))
			},
		},
		{
			name: "the offer hold over: reads again", items: []Item{raiseStack(1)},
			setup: func(b *Brain) {
				b.raise.last = pcID
				b.raiseProposed(msgResAlreadyProposed, now.Add(-raiseProposedHold))
				b.world.Target = pcID
			},
			want: ActUseItem, item: scrollResurrection, object: pcID,
		},
		{
			name: "knows Resurrection, on reuse: no scroll", skills: []int32{SkillResurrection}, items: []Item{raiseStack(1)},
			setup: func(b *Brain) { b.world.skillReady[SkillResurrection] = now.Add(time.Minute) },
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := mysticBrain(t, classHumanMystic, 20, RoleSupport, "", tt.skills...)
			raiseParty(b, Command{}, pcID, pcID)
			b.world.Apply(ItemList{Items: tt.items}, t0)
			if tt.setup != nil {
				tt.setup(b)
			}
			a, ok := b.ruleRaise(now)
			switch {
			case tt.want == ActUseItem:
				if !ok || a.kind != ActUseItem || a.item != tt.item || a.object != tt.object || a.skill == 0 {
					t.Fatalf("ruleRaise = kind %d item %d object %#x skill %d, %v; want a read of %d on %#x", a.kind, a.item, a.object, a.skill, ok, tt.item, tt.object)
				}
				obj := raiseScrollObj
				if tt.item == scrollBlessedResurrection {
					obj = blessedScrollObj
				}
				if !bytes.Equal(a.payload, botwire.EncodeUseItem(obj)) {
					t.Fatalf("payload % x, want UseItem of %#x", a.payload, obj)
				}
			case tt.want != ActHold:
				if !ok || a.kind != tt.want || a.object != tt.object {
					t.Fatalf("ruleRaise = kind %d object %#x, %v; want kind %d object %#x", a.kind, a.object, ok, tt.want, tt.object)
				}
			case ok != tt.hold || a.kind != 0:
				t.Fatalf("ruleRaise = kind %d, %v; want nothing sent, matched %v", a.kind, ok, tt.hold)
			}
		})
	}
}

// TestRaiseScrollSent checks that a scroll read going out is held as a
// cast in flight (raiseSent): the rule waits castTimeout, then may read
// again; and that the server's msgResAlreadyProposed ends it and holds the
// corpse for raiseProposedHold.
func TestRaiseScrollSent(t *testing.T) {
	now := at(time.Second)
	b := mysticBrain(t, classHumanMystic, 20, RoleSupport, "")
	raiseParty(b, Command{}, pcID, pcID)
	b.world.Apply(ItemList{Items: []Item{raiseStack(2)}}, t0)
	b.world.Target = pcID
	a, ok := b.ruleRaise(now)
	if !ok || a.kind != ActUseItem {
		t.Fatalf("ruleRaise = kind %d, %v; want a read", a.kind, ok)
	}
	b.raiseSent(a, now)
	if a, ok := b.ruleRaise(now.Add(time.Second)); !ok || a.kind != 0 {
		t.Fatalf("read in flight: ruleRaise = kind %d, %v; want a hold", a.kind, ok)
	}
	if a, ok := b.ruleRaise(now.Add(castTimeout)); !ok || a.kind != ActUseItem {
		t.Fatalf("past castTimeout: ruleRaise = kind %d, %v; want a read again", a.kind, ok)
	}
	b.raiseSent(a, now.Add(castTimeout))
	b.raiseProposed(msgResAlreadyProposed, now.Add(castTimeout+time.Second))
	if b.castPending(now.Add(castTimeout + time.Second)) {
		t.Fatal("msgResAlreadyProposed left the read in flight")
	}
	if a, ok := b.ruleRaise(now.Add(castTimeout + 2*time.Second)); ok || a.kind != 0 {
		t.Fatalf("already offered: ruleRaise = kind %d, %v; want no match", a.kind, ok)
	}
}

// TestRaiseClaims checks one raiser per corpse (#943): of two raisers of
// a process only the first casts on a corpse; the second takes another
// dead member, or none; once the first stops renewing its claim, the
// second raises after raiseClaimFor; a nil table claims everything.
func TestRaiseClaims(t *testing.T) {
	now := at(time.Second)
	newRaiser := func(id int32, claims *RaiseClaims, dead ...int32) *Brain {
		b := mysticBrain(t, classCleric, 20, RoleSupport, "", SkillResurrection)
		b.world.Self.ObjectID = id
		raiseParty(b, Command{}, pcID, dead...)
		b.cfg.Raises = claims
		return b
	}
	claims := NewRaiseClaims()
	first, second := newRaiser(selfID, claims, pcID), newRaiser(selfID+1, claims, pcID)
	first.world.Target, second.world.Target = pcID, pcID
	a, ok := first.ruleRaise(now)
	if !ok {
		t.Fatal("first raiser: no raise")
	}
	wantCast(t, a, SkillResurrection, pcID)
	if a, ok := second.ruleRaise(now); ok || a.kind != 0 {
		t.Fatalf("second raiser: ruleRaise = kind %d, %v; want no match", a.kind, ok)
	}
	// The first renews its claim while its cast is in flight.
	first.castAt, first.castSkill, first.castObject = now, SkillResurrection, pcID
	if _, ok := first.ruleRaise(now.Add(raiseClaimFor - time.Second)); !ok {
		t.Fatal("first raiser: no hold while casting")
	}
	if _, ok := second.ruleRaise(now.Add(raiseClaimFor)); ok {
		t.Fatal("second raiser raised a corpse whose claim was renewed")
	}
	if a, ok := second.ruleRaise(now.Add(2*raiseClaimFor - time.Second)); !ok {
		t.Fatal("second raiser: no raise once the claim lapsed")
	} else {
		wantCast(t, a, SkillResurrection, pcID)
	}

	other := NewRaiseClaims()
	first, second = newRaiser(selfID, other, pcID, rowPC2), newRaiser(selfID+1, other, pcID, rowPC2)
	first.world.Target, second.world.Target = pcID, rowPC2
	if a, _ := first.ruleRaise(now); a.object != pcID {
		t.Fatalf("first raiser: object %#x, want the leader", a.object)
	}
	if a, ok := second.ruleRaise(now); !ok {
		t.Fatal("second raiser: no raise of the other member")
	} else {
		wantCast(t, a, SkillResurrection, rowPC2)
	}

	var none *RaiseClaims
	if !none.Claim(pcID, selfID, now) || !none.Claim(pcID, selfID+1, now) {
		t.Error("a nil table refused a claim")
	}
}

// TestRaiseScrollWants checks the supply tier's Scrolls of Resurrection
// (#943, owner decision 2026-12-01): a bot of level 20 or over with no raise
// skill keeps Supply.RaiseScrolls of them while in a party, buys them only
// in a visit another want makes due, never the Blessed one, and keeps both
// from the junk.
func TestRaiseScrollWants(t *testing.T) {
	for _, tt := range []struct {
		name  string
		level int32
		party bool
		skill bool
		have  int32
		keep  int32 // Supply.RaiseScrolls
		want  int32 // 0: none
	}{
		{name: "none carried", level: 20, party: true, keep: 2, want: 2},
		{name: "one carried", level: 20, party: true, have: 1, keep: 2, want: 1},
		{name: "two carried", level: 20, party: true, have: 2, keep: 2},
		{name: "no party", level: 20, keep: 2},
		{name: "level 19", level: 19, party: true, keep: 2},
		{name: "knows Resurrection", level: 20, party: true, skill: true, keep: 2},
		{name: "RaiseScrolls 0", level: 20, party: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := newMeterBrain(t, classHumanFight, wielded(1, ngSword))
			b.world.Self.Level = tt.level
			b.persona.Supply.RaiseScrolls = tt.keep
			b.cfg.Travel.spawnedSold[scrollResurrection] = true
			if tt.party {
				inParty(b, 100, 100)
			}
			if tt.skill {
				b.world.Skills[SkillResurrection] = KnownSkill{ID: SkillResurrection, Level: 1}
			}
			if tt.have > 0 {
				b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: raiseStack(tt.have)}}}, t0)
			}
			var want []buyRow
			if tt.want > 0 {
				want = []buyRow{{Item: scrollResurrection, Count: tt.want}}
			}
			if got := b.raiseScrollWants(); !slices.Equal(got, want) {
				t.Fatalf("raiseScrollWants = %v, want %v", got, want)
			}
		})
	}

	b := newMeterBrain(t, classHumanFight, wielded(1, ngSword))
	b.world.Self.Level = 20
	b.persona.Supply.RaiseScrolls = 2
	b.cfg.Travel.spawnedSold[scrollResurrection] = true
	inParty(b, 100, 100)
	has := func() bool {
		return slices.ContainsFunc(b.shopWants(true), func(r buyRow) bool { return r.Item == scrollResurrection })
	}
	if !has() {
		t.Error("a visit due for the supplies buys no Scroll of Resurrection")
	}
	rows := b.shopWants(true)
	stock := make([]Item, 0, len(rows))
	for i, r := range rows {
		if r.Item != scrollResurrection {
			stock = append(stock, Item{ObjectID: int32(0x31000000 + i), TemplateID: r.Item, Count: r.Count})
		}
	}
	changes := make([]ItemChange, 0, len(stock))
	for _, it := range stock {
		changes = append(changes, ItemChange{State: ItemAdded, Item: it})
	}
	b.world.Apply(InventoryUpdate{Changes: changes}, t0)
	if got := b.shopWants(true); len(got) != 0 {
		t.Errorf("only the scrolls wanted: shopWants = %v, want none (a rider makes no visit due)", got)
	}
	for _, id := range []int32{scrollResurrection, scrollBlessedResurrection} {
		if !b.keeps(id) {
			t.Errorf("keeps(%d) = false, want true", id)
		}
	}
}

func raiseStack(n int32) Item {
	return Item{ObjectID: raiseScrollObj, TemplateID: scrollResurrection, Count: n, SubCategory: 5}
}

func blessedStack(n int32) Item {
	return Item{ObjectID: blessedScrollObj, TemplateID: scrollBlessedResurrection, Count: n, SubCategory: 5}
}

// TestRaiseShipped checks the raises against the shipped datapack when
// BOT_DATAPACK_XML names its data/xml directory, and skips otherwise: the
// raise skills and the scrolls' skills target a player's corpse, and Mass
// Resurrection a clan or alliance one, so it is no raise of a party mate.
func TestRaiseShipped(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatal(err)
	}
	skills := dp.Skills
	for id, want := range map[int32]string{
		SkillResurrection: "CORPSE_PLAYER", skillBlessedResurrection: "CORPSE_PLAYER",
		skillScrollResurrection: "CORPSE_PLAYER", skillBlessedScrollResurrect: "CORPSE_PLAYER", 1254: "CORPSE_ALLY",
	} {
		if got := skills[datapack.SkillRef{ID: id, Level: 1}].Target; got != want {
			t.Errorf("skill %d targets %q, want %q", id, got, want)
		}
	}
}
