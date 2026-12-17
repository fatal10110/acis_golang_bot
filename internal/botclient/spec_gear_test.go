package botclient_test

// The gear's specs (docs/new-brain.md section 2, package gear): the bot wears
// the best piece it carries, seen from outside. The frames of its errands are
// read through gearFrame, which the enchant and dye specs read theirs with
// too: a frame the suite has no decoder for (RequestEnchantItem,
// RequestHennaEquip, RequestHennaUnequip) is compared raw with the encoder's
// bytes, which round-trip against the shared module's decoders (botwire
// client_fields_test.go), the way the market's specs read its store frames.

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// gearFrame plays s on to the next frame rule wrote and returns it raw. What
// the bot writes between, under no rule (its position reports) or under
// another, is passed over.
func (s *spec) gearFrame(rule string, within time.Duration) botclient.Sent {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		for len(s.sent) > 0 {
			f := s.sent[0]
			s.sent = s.sent[1:]
			if f.Rule == rule {
				return f
			}
		}
		due := s.d.Due()
		if due.IsZero() || due.After(deadline) {
			s.t.Fatalf("no frame of %q within %s", rule, within)
		}
		s.now = due
		if _, err := s.d.Wake(due); err != nil {
			s.t.Fatalf("wake: %v", err)
		}
		s.sent = append(s.sent, s.d.Sent()...)
	}
}

// gearWantRaw fails the spec unless the next frame rule writes, within the
// bound, is exactly want.
func (s *spec) gearWantRaw(rule string, within time.Duration, want []byte) {
	s.t.Helper()
	if f := s.gearFrame(rule, within); !bytes.Equal(f.Frame, want) {
		s.t.Fatalf("next frame of %q = %x, want %x", rule, f.Frame, want)
	}
}

// gearWantUse fails the spec unless the next frame rule writes, within the
// bound, is a UseItem of object obj.
func (s *spec) gearWantUse(rule string, within time.Duration, obj int32) {
	s.t.Helper()
	f := s.gearFrame(rule, within)
	p, err := botwire.DecodeClientPacket(f.Frame)
	if err != nil {
		s.t.Fatalf("frame of %q: %v", rule, err)
	}
	if want := (botwire.ClientUseItem{ObjectID: obj}); p != want {
		s.t.Fatalf("next frame of %q = %#v, want %#v", rule, p, want)
	}
}

// gearUses plays s on for d and returns the objects rule used (UseItem), in
// order, the frames of other rules passed over.
func (s *spec) gearUses(rule string, d time.Duration) []int32 {
	s.t.Helper()
	var objs []int32
	for _, f := range s.played(d) {
		if f.Rule != rule {
			continue
		}
		p, err := botwire.DecodeClientPacket(f.Frame)
		if err != nil {
			s.t.Fatalf("frame of %q: %v", rule, err)
		}
		u, ok := p.(botwire.ClientUseItem)
		if !ok {
			s.t.Fatalf("frame of %q = %#v, want a UseItem", rule, p)
		}
		objs = append(objs, u.ObjectID)
	}
	return objs
}

// gearQuiet plays s on for d and fails the spec when rule writes a frame.
func (s *spec) gearQuiet(rule string, d time.Duration) {
	s.t.Helper()
	for _, f := range s.played(d) {
		if f.Rule == rule {
			s.t.Fatalf("%q wrote %x within %s, want it quiet", rule, f.Frame, d)
		}
	}
}

// The gear specs' cast: the templates of the gear tests (items.xml), the
// classes that wear them, and the body part masks of the server's ItemList.
const (
	gearRule = "gear"

	gearShortSword  int32 = 1
	gearLongSword   int32 = 2
	gearFalchion    int32 = 68
	gearSquireShirt int32 = 1146
	gearLeatherShrt int32 = 22
	gearSalamander  int32 = 396 // a D-grade full armor
	gearArtisanSwd  int32 = 126 // a D-grade sword
	gearBuckler     int32 = 20
	gearConjuror    int32 = 1304 // a two-handed blunt weapon
	gearTwoHanded   int32 = 124  // a D-grade two-handed sword
	gearMagicRing   int32 = 116
	gearRingKnow    int32 = 875
	gearRingAnguish int32 = 876
	gearPlainBow    int32 = 14
	gearWoodenArrow int32 = 17

	gearClassFighter int32 = 0
	gearClassKnight  int32 = 4
	gearClassHawkeye int32 = 9
	gearClassMystic  int32 = 10

	gearExpertise    int32 = 239
	gearGradePenalty int32 = 4267

	gearRHand     int32 = 0x0080
	gearLHand     int32 = 0x0100
	gearChest     int32 = 0x0400
	gearFullArmor int32 = 0x8000
	gearBothHands int32 = 0x4000
	gearFingers   int32 = 0x0030

	// gearWithin bounds the wait for a frame the gear errand writes at once.
	gearWithin = 30 * time.Second
)

// gearItem is template tmpl as object obj of body part mask part, worn when
// on.
func gearItem(obj, tmpl, part int32, on bool) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: tmpl, Count: 1, Equipped: on, BodySlot: part}
}

// gearConfig is the default persona over game data with the gear tests'
// templates.
func gearConfig() botclient.BrainConfig {
	cfg := specConfig()
	cfg.Travel = botclient.GearSpecTravel()
	return cfg
}

// gearBot enters a level 10 bot of class with Expertise at level expertise
// (0 for none), wearing and carrying items.
func gearBot(t *testing.T, cfg botclient.BrainConfig, class, expertise int32, items ...botclient.Item) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	burst := []botclient.Event{me(class, 10, 0), botclient.ItemList{Items: items}}
	if expertise > 0 {
		burst = append(burst, botclient.SkillList{Skills: []botclient.KnownSkill{{ID: gearExpertise, Level: expertise, Passive: true}}})
	}
	s.enter(burst...)
	return s
}

// gearWorn is the server's InventoryUpdate after the bot put on, and took
// off, the pieces: each of on is now worn, each of off no longer.
func gearWorn(on, off []botclient.Item) botclient.InventoryUpdate {
	var u botclient.InventoryUpdate
	for _, it := range off {
		it.Equipped = false
		u.Changes = append(u.Changes, botclient.ItemChange{State: botclient.ItemModified, Item: it})
	}
	for _, it := range on {
		it.Equipped = true
		u.Changes = append(u.Changes, botclient.ItemChange{State: botclient.ItemModified, Item: it})
	}
	return u
}

// Features: gear.
//
// TestSpecGearWearsTheBetterPiece has the bot put on the piece it carries
// that beats the one it wears, wait for the server's answer without a second
// UseItem, and use nothing more once the inventory shows it worn.
func TestSpecGearWearsTheBetterPiece(t *testing.T) {
	worn, better := gearItem(201, gearShortSword, gearRHand, true), gearItem(210, gearLongSword, gearRHand, false)
	s := gearBot(t, gearConfig(), gearClassFighter, 0, worn, better)
	s.gearWantUse(gearRule, gearWithin, better.ObjectID)
	s.gearQuiet(gearRule, 4*time.Second)
	s.feed(gearWorn([]botclient.Item{better}, []botclient.Item{worn}))
	s.gearQuiet(gearRule, time.Minute)
}

// Features: gear.
//
// TestSpecGearWearsTheBestFirst has the bot put on the best of the pieces it
// carries that beat the one it wears, and leave the lesser one: the falchion
// over the long sword over the short sword, and no UseItem for the long sword
// after.
func TestSpecGearWearsTheBestFirst(t *testing.T) {
	worn, long, falchion := gearItem(201, gearShortSword, gearRHand, true), gearItem(210, gearLongSword, gearRHand, false), gearItem(211, gearFalchion, gearRHand, false)
	s := gearBot(t, gearConfig(), gearClassFighter, 0, worn, long, falchion)
	s.gearWantUse(gearRule, gearWithin, falchion.ObjectID)
	s.feed(gearWorn([]botclient.Item{falchion}, []botclient.Item{worn}))
	s.gearQuiet(gearRule, time.Minute)
}

// Features: gear.
//
// TestSpecGearRetriesOnceThenRefuses has the bot use a piece once more when
// the server leaves it unworn for gearTimeout (the server defers a toggle
// during a swing or a cast and may drop it), and refuse it for good when the
// retry goes unanswered too: two UseItems in all, the second 5 s after the
// first, and none ever again.
func TestSpecGearRetriesOnceThenRefuses(t *testing.T) {
	worn, better := gearItem(201, gearShortSword, gearRHand, true), gearItem(210, gearLongSword, gearRHand, false)
	s := gearBot(t, gearConfig(), gearClassFighter, 0, worn, better)
	s.gearWantUse(gearRule, gearWithin, better.ObjectID)
	first := s.now
	s.gearQuiet(gearRule, 4*time.Second)
	s.gearWantUse(gearRule, 4*time.Second, better.ObjectID)
	if gap := s.now.Sub(first); gap < 5*time.Second || gap > 8*time.Second {
		t.Fatalf("the retry came %s after the first use, want it after 5 s", gap)
	}
	if uses := s.gearUses(gearRule, 10*time.Minute); len(uses) != 0 {
		t.Fatalf("the refused piece was used %v again", uses)
	}
}

// Features: gear.
//
// TestSpecGearRetryIsAPerPieceBound has a piece the server wears at the retry
// stay worn: one retry costs one UseItem, then nothing more is sent for it.
func TestSpecGearRetryIsAPerPieceBound(t *testing.T) {
	worn, better := gearItem(201, gearShortSword, gearRHand, true), gearItem(210, gearLongSword, gearRHand, false)
	s := gearBot(t, gearConfig(), gearClassFighter, 0, worn, better)
	s.gearWantUse(gearRule, gearWithin, better.ObjectID)
	s.gearWantUse(gearRule, gearWithin, better.ObjectID)
	s.feed(gearWorn([]botclient.Item{better}, []botclient.Item{worn}))
	s.gearQuiet(gearRule, time.Minute)
}

// Features: gear.
//
// TestSpecGearWaitsWhileBusy has the bot put nothing on while it moves, fights,
// sits or stands up, trades or is dead, or with the gear errand off in its
// persona, and put the piece on once it is free: the server defers a toggle
// during a move, a swing, a cast or a posture change, and the bot's next
// click replaces the deferred one.
func TestSpecGearWaitsWhileBusy(t *testing.T) {
	worn, better := gearItem(201, gearShortSword, gearRHand, true), gearItem(210, gearLongSword, gearRHand, false)
	for _, tt := range []struct {
		name string
		busy botclient.Event
		// quiet is how long the gear errand stays silent from the event: a
		// bound inside the busy state, which ends by itself or by free.
		quiet time.Duration
		free  botclient.Event
		// never is set where the bot does not put the piece on afterwards.
		never bool
	}{
		{name: "in combat", busy: botclient.AutoAttackStart{ObjectID: selfID}, quiet: time.Minute, free: botclient.AutoAttackStop{ObjectID: selfID}},
		{name: "moving", busy: botclient.MoveToLocation{ObjectID: selfID, Dest: botclient.Point{X: 1000}}, quiet: 5 * time.Second},
		{name: "sitting down", busy: botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting}, quiet: 2 * time.Second},
		{name: "standing up", busy: botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitStanding}, quiet: 2 * time.Second},
		{name: "in a trade", busy: botclient.TradeStart{PartnerID: 0x10000077}, quiet: 5 * time.Second, free: botclient.SendTradeDone{}},
		{name: "dead", busy: botclient.Die{ObjectID: selfID}, quiet: 10 * time.Minute, never: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := gearBot(t, gearConfig(), gearClassFighter, 0, worn, better)
			s.feed(tt.busy)
			s.gearQuiet(gearRule, tt.quiet)
			if tt.never {
				return
			}
			if tt.free != nil {
				s.feed(tt.free)
			}
			s.gearWantUse(gearRule, gearWithin, better.ObjectID)
		})
	}
	t.Run("with the gear errand off", func(t *testing.T) {
		cfg := gearConfig()
		cfg.Persona.Gear.Equip = false
		s := gearBot(t, cfg, gearClassFighter, 0, worn, better)
		s.gearQuiet(gearRule, 10*time.Minute)
	})
}

// Features: gear.
//
// TestSpecGearSwapsAPairOfRings has the bot, wearing two rings, replace the
// lesser one with a better ring it carries: the server wears a new ring in
// the left slot (itemcontainer/inventory.go equipPaired), so the bot first
// uses the lesser ring, which takes it off, and wears the new one once it is
// off. No piece of the pair is used after.
func TestSpecGearSwapsAPairOfRings(t *testing.T) {
	low, high := gearItem(208, gearMagicRing, gearFingers, true), gearItem(209, gearRingAnguish, gearFingers, true)
	ring := gearItem(210, gearRingKnow, gearFingers, false)
	s := gearBot(t, gearConfig(), gearClassMystic, 0, high, low, ring)
	s.gearWantUse(gearRule, gearWithin, low.ObjectID)
	s.gearQuiet(gearRule, 4*time.Second)
	s.feed(gearWorn(nil, []botclient.Item{low}))
	s.gearWantUse(gearRule, gearWithin, ring.ObjectID)
	s.feed(gearWorn([]botclient.Item{ring}, nil))
	s.gearQuiet(gearRule, time.Minute)
}

// Features: gear.
//
// TestSpecGearWearsJewelryByPolicy has the bot wear a ring it carries only
// while the persona has it wear jewelry.
func TestSpecGearWearsJewelryByPolicy(t *testing.T) {
	ring := gearItem(210, gearRingKnow, gearFingers, false)
	for _, jewelry := range []bool{true, false} {
		cfg := gearConfig()
		cfg.Persona.Gear.Jewelry = jewelry
		s := gearBot(t, cfg, gearClassMystic, 0, ring)
		if jewelry {
			s.gearWantUse(gearRule, gearWithin, ring.ObjectID)
			continue
		}
		s.gearQuiet(gearRule, time.Minute)
	}
}

// Features: gear.
//
// TestSpecGearWearsATwoHander has a knight wearing a sword and a shield put
// on a two-handed weapon it carries: the server takes the shield off with it,
// and the bot wears nothing more once the inventory shows that.
func TestSpecGearWearsATwoHander(t *testing.T) {
	sword, shield := gearItem(201, gearShortSword, gearRHand, true), gearItem(204, gearBuckler, gearLHand, true)
	big := gearItem(220, gearTwoHanded, gearBothHands, false)
	s := gearBot(t, gearConfig(), gearClassKnight, 1, sword, shield, big)
	s.gearWantUse(gearRule, gearWithin, big.ObjectID)
	s.feed(gearWorn([]botclient.Item{big}, []botclient.Item{sword, shield}))
	s.gearQuiet(gearRule, time.Minute)
}

// Features: gear.
//
// TestSpecGearWearsTheWeaponBeforeTheArmor has the bot put on the better of
// its pieces slot by slot, the weapon's slot first, whichever piece it came
// by first.
func TestSpecGearWearsTheWeaponBeforeTheArmor(t *testing.T) {
	sword, shirt := gearItem(201, gearShortSword, gearRHand, true), gearItem(202, gearSquireShirt, gearChest, true)
	newShirt, newSword := gearItem(212, gearLeatherShrt, gearChest, false), gearItem(210, gearLongSword, gearRHand, false)
	s := gearBot(t, gearConfig(), gearClassFighter, 0, sword, shirt, newShirt, newSword)
	s.gearWantUse(gearRule, gearWithin, newSword.ObjectID)
	s.feed(gearWorn([]botclient.Item{newSword}, []botclient.Item{sword}))
	s.gearWantUse(gearRule, gearWithin, newShirt.ObjectID)
	s.feed(gearWorn([]botclient.Item{newShirt}, []botclient.Item{shirt}))
	s.gearQuiet(gearRule, time.Minute)
}

// Features: gear.
//
// TestSpecGearKeepsToTheGradeItKnows has the bot wear a piece of a crystal
// grade only once its Expertise skill reaches the grade: the server holds
// the grade penalty on a piece above it.
func TestSpecGearKeepsToTheGradeItKnows(t *testing.T) {
	worn, dGrade := gearItem(201, gearShortSword, gearRHand, true), gearItem(210, gearArtisanSwd, gearRHand, false)
	for _, tt := range []struct {
		name      string
		expertise int32
		want      bool
	}{
		{name: "no Expertise", expertise: 0},
		{name: "Expertise D", expertise: 1, want: true},
		{name: "Expertise C", expertise: 2, want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := gearBot(t, gearConfig(), gearClassFighter, tt.expertise, worn, dGrade)
			if tt.want {
				s.gearWantUse(gearRule, gearWithin, dGrade.ObjectID)
				return
			}
			s.gearQuiet(gearRule, time.Minute)
		})
	}
}

// Features: gear.
//
// TestSpecGearWearsWhatTheClassWields has the bot wear only the weapons its
// class wields: a fighter the sword, a knight the sword and the two-handed
// blunt, a mystic the wand, none of them the other's.
func TestSpecGearWearsWhatTheClassWields(t *testing.T) {
	const (
		wand int32 = 6 // Apprentice's Wand, a magical blunt weapon
	)
	for _, tt := range []struct {
		name   string
		class  int32
		weapon int32
		part   int32
		want   bool
	}{
		{name: "a fighter, a sword", class: gearClassFighter, weapon: gearLongSword, part: gearRHand, want: true},
		{name: "a knight, a two-handed blunt", class: gearClassKnight, weapon: gearConjuror, part: gearBothHands, want: true},
		{name: "a mystic, a sword", class: gearClassMystic, weapon: gearLongSword, part: gearRHand},
		{name: "a mystic, a wand", class: gearClassMystic, weapon: wand, part: gearRHand, want: true},
		{name: "a fighter, a wand", class: gearClassFighter, weapon: wand, part: gearRHand},
	} {
		t.Run(tt.name, func(t *testing.T) {
			piece := gearItem(210, tt.weapon, tt.part, false)
			s := gearBot(t, gearConfig(), tt.class, 0, piece)
			if tt.want {
				s.gearWantUse(gearRule, gearWithin, piece.ObjectID)
				return
			}
			s.gearQuiet(gearRule, time.Minute)
		})
	}
}

// Features: gear.
//
// TestSpecGearTakesOffForTheGradePenalty has the bot take off what the server
// holds the grade penalty on, once its skill list shows the penalty: an armor
// piece of a grade above its Expertise, before a weapon; a weapon only when
// it carries one of its grade to put on in its place; nothing within its
// Expertise or without the penalty. The weapon it took off is not put back.
func TestSpecGearTakesOffForTheGradePenalty(t *testing.T) {
	mail, artisan := gearItem(230, gearSalamander, gearFullArmor, true), gearItem(231, gearArtisanSwd, gearRHand, true)
	spare := gearItem(232, gearShortSword, gearRHand, false)
	for _, tt := range []struct {
		name      string
		expertise int32
		penalty   bool
		items     []botclient.Item
		want      int32 // the object used first, 0 for none
	}{
		{name: "an armor piece", penalty: true, items: []botclient.Item{mail}, want: mail.ObjectID},
		{name: "the armor before the weapon", penalty: true, items: []botclient.Item{artisan, spare, mail}, want: mail.ObjectID},
		{name: "a weapon with one to replace it", penalty: true, items: []botclient.Item{artisan, spare}, want: artisan.ObjectID},
		{name: "a weapon with nothing to replace it", penalty: true, items: []botclient.Item{artisan}},
		{name: "within the Expertise", expertise: 1, penalty: true, items: []botclient.Item{mail}},
		{name: "no penalty from the server", items: []botclient.Item{mail}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpec(t, gearConfig())
			skills := []botclient.KnownSkill{}
			if tt.expertise > 0 {
				skills = append(skills, botclient.KnownSkill{ID: gearExpertise, Level: tt.expertise, Passive: true})
			}
			if tt.penalty {
				skills = append(skills, botclient.KnownSkill{ID: gearGradePenalty, Level: 1, Passive: true})
			}
			s.enter(me(gearClassFighter, 20, 0), botclient.ItemList{Items: tt.items}, botclient.SkillList{Skills: skills})
			if tt.want == 0 {
				s.gearQuiet(gearRule, time.Minute)
				return
			}
			s.gearWantUse(gearRule, gearWithin, tt.want)
			if tt.want != artisan.ObjectID {
				return
			}
			s.gearQuiet(gearRule, 4*time.Second)
			s.feed(gearWorn(nil, []botclient.Item{artisan}))
			s.gearWantUse(gearRule, gearWithin, spare.ObjectID)
		})
	}
}

// Features: gear.
//
// TestSpecGearWaitsForTheArrows has an archer put on a bow only with arrows
// of its grade in the bag: the server refuses every attack of a bow with
// none, so the bot keeps what it wields until it has them. It never uses the
// arrows themselves, which the server loads into the bow by itself.
func TestSpecGearWaitsForTheArrows(t *testing.T) {
	bow := gearItem(303, gearPlainBow, gearBothHands, false)
	arrows := botclient.Item{ObjectID: 310, TemplateID: gearWoodenArrow, Count: 500, BodySlot: gearLHand}
	s := gearBot(t, gearConfig(), gearClassHawkeye, 0, bow)
	s.gearQuiet(gearRule, time.Minute)
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: arrows}}})
	s.gearWantUse(gearRule, gearWithin, bow.ObjectID)
	s.feed(gearWorn([]botclient.Item{bow}, nil))
	s.gearQuiet(gearRule, time.Minute)
}

// Features: gear.
//
// TestSpecGearLeavesWhatIsBetter has the bot use no piece it carries that
// does not beat the one it wears: a lesser sword, a lesser shirt and the same
// sword again. When the worn falchion comes off, the two alike are told apart
// by the lower object id.
func TestSpecGearLeavesWhatIsBetter(t *testing.T) {
	worn, shirt := gearItem(201, gearFalchion, gearRHand, true), gearItem(202, gearLeatherShrt, gearChest, true)
	lesser := []botclient.Item{gearItem(210, gearLongSword, gearRHand, false), gearItem(211, gearSquireShirt, gearChest, false), gearItem(212, gearFalchion, gearRHand, false)}
	s := gearBot(t, gearConfig(), gearClassFighter, 0, append([]botclient.Item{worn, shirt}, lesser...)...)
	s.gearQuiet(gearRule, time.Minute)
	s.feed(gearWorn(nil, []botclient.Item{worn}))
	s.gearWantUse(gearRule, gearWithin, worn.ObjectID)
}

// Features: gear.
//
// TestSpecGearWearsAShieldByClass has the bot wear a shield it carries only
// if its class carries one: a fighter does, a mystic does not.
func TestSpecGearWearsAShieldByClass(t *testing.T) {
	shield := gearItem(204, gearBuckler, gearLHand, false)
	for _, tt := range []struct {
		name  string
		class int32
		want  bool
	}{
		{name: "a fighter", class: gearClassFighter, want: true},
		{name: "a mystic", class: gearClassMystic},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := gearBot(t, gearConfig(), tt.class, 0, shield)
			if tt.want {
				s.gearWantUse(gearRule, gearWithin, shield.ObjectID)
				return
			}
			s.gearQuiet(gearRule, time.Minute)
		})
	}
}

// Features: gear.
//
// TestSpecGearWearsAFullArmorOverThePieces has the bot put on a full-body
// armor that beats the chest and legs pieces it wears, in one UseItem: the
// server takes the legs off with it. Its D grade waits for the Expertise.
func TestSpecGearWearsAFullArmorOverThePieces(t *testing.T) {
	shirt, pants := gearItem(202, gearSquireShirt, gearChest, true), gearItem(203, 1147, 0x0800, true)
	mail := gearItem(230, gearSalamander, gearFullArmor, false)
	s := gearBot(t, gearConfig(), gearClassFighter, 0, shirt, pants, mail)
	s.gearQuiet(gearRule, time.Minute)
	s = gearBot(t, gearConfig(), gearClassFighter, 1, shirt, pants, mail)
	s.gearWantUse(gearRule, gearWithin, mail.ObjectID)
	s.feed(gearWorn([]botclient.Item{mail}, []botclient.Item{shirt, pants}))
	s.gearQuiet(gearRule, time.Minute)
}
