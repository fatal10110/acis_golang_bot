package botclient_test

// The gear's specs of armor sets (gear_sets.go) and the pieces beside them:
// what the bot wears from a set it carries, and what it keeps of one it
// wears. The server's answer to each UseItem is played by gearSetsWear.

import (
	"context"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The body part masks of the set pieces beside gearChest and gearLHand
// (the server's ItemList).
const (
	gearLegs int32 = 0x0800
	gearHead int32 = 0x0040
)

// The pieces of GearSetsTravel's set S (a chest, legs, head and shield) and of
// the pieces beside it, made-up light armor (gear_sets_test.go setTemplates).
const (
	gearSetsSetChest    int32 = 91001 // P. Def 30
	gearSetsSetLegs     int32 = 91002 // P. Def 20
	gearSetsSetHead     int32 = 91003 // P. Def 10
	gearSetsSetShield   int32 = 91004 // S. Def 100
	gearSetsMixLegs     int32 = 91005 // P. Def 25: beats the set's legs by less than its bonus
	gearSetsBigLegs     int32 = 91006 // P. Def 40: by more
	gearSetsPlainShield int32 = 91007 // S. Def 110
	gearSetsFullChest   int32 = 91010 // the full armor set F, P. Def 45
	gearSetsFullHead    int32 = 91011 // P. Def 8
	gearSetsOldShirt    int32 = 91020 // P. Def 10
	gearSetsOldPants    int32 = 91021 // P. Def 6
	gearSetsOldHead     int32 = 91022 // P. Def 12
	gearSetsStrongShirt int32 = 91023 // P. Def 32: beats the set's chest alone
)

// The recorded pieces of #944, by their real ids and stats.
const (
	gearSetsMithrilPlate     int32 = 58   // heavy chest, D, P. Def 95
	gearSetsMithrilGaiters   int32 = 59   // heavy legs, D, P. Def 61
	gearSetsBronzeHelmet     int32 = 46   // head, D, P. Def 33
	gearSetsBrigandineTunic  int32 = 352  // heavy chest, D, P. Def 103
	gearSetsKiteShield       int32 = 629  // shield, D, S. Def 142
	gearSetsDevotionTunic    int32 = 1101 // robe chest, P. Def 30
	gearSetsDevotionSocks    int32 = 1104 // robe legs, P. Def 19
	gearSetsKnowledgeTunic   int32 = 436  // robe chest, D, P. Def 49
	gearSetsLeatherHelmetLow int32 = 44   // head, P. Def 23
)

// The pieces and the classes of the OtherArmor game data (#984) and of the
// spot sets' (#1040).
const (
	gearSetsGladiator    int32 = 2
	gearSetsPaladin      int32 = 5
	gearSetsHeavyMastery int32 = 231   // Heavy Armor Mastery
	gearSetsLightTop     int32 = 92003 // light chest, P. Def 40
	gearSetsLightBottom  int32 = 92004 // light legs, P. Def 25
	gearSetsHeavyTop     int32 = 92005
	gearSetsHeavyBottom  int32 = 92006
	gearSetsStrChest     int32 = 92101
	gearSetsStrLegs      int32 = 92102
	gearSetsEvaChest     int32 = 92103
	gearSetsEvaLegs      int32 = 92104
)

// gearSetsConfig is gearConfig over the set tests' game data and a set bonus
// of bonus (the default's when negative).
func gearSetsConfig(bonus float64) botclient.BrainConfig {
	cfg := specConfig()
	cfg.Travel = botclient.GearSetsTravel()
	if bonus >= 0 {
		cfg.Persona.Gear.SetBonus = bonus
	}
	return cfg
}

// gearSetsNext plays s on to the next frame the gear rule writes within the
// bound, a UseItem, and stops there: the bot is answered before it retries. It
// reports false when none comes.
func gearSetsNext(s *spec, within time.Duration) (botwire.ClientUseItem, bool) {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		for len(s.sent) > 0 {
			f := s.sent[0]
			s.sent = s.sent[1:]
			if f.Rule != gearRule {
				continue
			}
			p, err := botwire.DecodeClientPacket(f.Frame)
			if err != nil {
				s.t.Fatalf("frame of %q: %v", gearRule, err)
			}
			u, ok := p.(botwire.ClientUseItem)
			if !ok {
				s.t.Fatalf("frame of %q = %#v, want a UseItem", gearRule, p)
			}
			return u, true
		}
		due := s.d.Due()
		if due.IsZero() || due.After(deadline) {
			s.now = deadline
			return botwire.ClientUseItem{}, false
		}
		s.now = due
		if _, err := s.d.Wake(due); err != nil {
			s.t.Fatalf("wake: %v", err)
		}
		s.sent = append(s.sent, s.d.Sent()...)
	}
}

// gearSetsServer answers a spec's bot as the server does: every UseItem of the
// gear rule is answered with the InventoryUpdate of the piece worn, the piece
// it replaces in its slot off (a full armor takes the legs too, a chest or
// legs the full armor).
type gearSetsServer struct {
	s   *spec
	inv []botclient.Item
}

// gearSetsWear is a server over items played to its end: the templates the
// bot used, in order, once the gear rule has been quiet for a minute. It fails
// the spec when the bot uses more than limit pieces.
func gearSetsWear(s *spec, items []botclient.Item, limit int) []int32 {
	s.t.Helper()
	srv := &gearSetsServer{s: s, inv: slices.Clone(items)}
	return srv.wear(limit)
}

// worn is the templates the bot wears, in the order of its items.
func (g *gearSetsServer) worn() []int32 {
	var out []int32
	for _, it := range g.inv {
		if it.Equipped {
			out = append(out, it.TemplateID)
		}
	}
	return out
}

// wear plays the spec on until the gear rule has been quiet for a minute and
// returns the templates it used, in order.
func (g *gearSetsServer) wear(limit int) []int32 {
	s := g.s
	s.t.Helper()
	var used []int32
	for range limit + 1 {
		use, ok := gearSetsNext(s, time.Minute)
		if !ok {
			return used
		}
		i := slices.IndexFunc(g.inv, func(it botclient.Item) bool { return it.ObjectID == use.ObjectID })
		if i < 0 {
			s.t.Fatalf("used object %d, which the bot does not carry", use.ObjectID)
		}
		var u botclient.InventoryUpdate
		change := func(it botclient.Item) {
			u.Changes = append(u.Changes, botclient.ItemChange{State: botclient.ItemModified, Item: it})
		}
		if g.inv[i].Equipped {
			g.inv[i].Equipped = false
			change(g.inv[i])
		} else {
			part := g.inv[i].BodySlot
			for j := range g.inv {
				o := &g.inv[j]
				covers := o.BodySlot == part || part == gearFullArmor && (o.BodySlot == gearChest || o.BodySlot == gearLegs) ||
					(part == gearChest || part == gearLegs) && o.BodySlot == gearFullArmor
				if o.Equipped && covers {
					o.Equipped = false
					change(*o)
				}
			}
			g.inv[i].Equipped = true
			change(g.inv[i])
		}
		used = append(used, g.inv[i].TemplateID)
		s.feed(u)
	}
	s.t.Fatalf("the gear rule still wrote after %d pieces: %v", limit, used)
	return nil
}

// gearSetsBot enters a level 10 human fighter carrying items, over the set
// tests' game data.
func gearSetsBot(t *testing.T, bonus float64, items ...botclient.Item) *spec {
	t.Helper()
	cfg := gearSetsConfig(bonus)
	s := newSpec(t, cfg)
	s.enter(me(gearClassFighter, 10, 0), botclient.ItemList{Items: items})
	return s
}

// Features: gear.
//
// TestSpecGearSetPieces: the bot wears the armor it carries by the set it
// completes (GearPolicy.SetBonus), piece by piece. Of a whole set and a
// pricier legs piece that beats the set's legs alone, it wears the set and
// never the legs; with no set bonus the legs beat it. A piece that breaks the
// set it wears is worn only when it beats the bonus (bigLegs does, mixLegs does
// not), one that completes a set is worn though a worn one is stronger (only
// with the bonus), and the set's shield counts only with the set.
func TestSpecGearSetPieces(t *testing.T) {
	const (
		chest, legs, head, shield = int32(1), int32(2), int32(3), int32(4)
	)
	old := []botclient.Item{gearItem(chest, gearSetsOldShirt, gearChest, true), gearItem(legs, gearSetsOldPants, gearLegs, true)}
	carriedSet := []botclient.Item{
		gearItem(11, gearSetsSetChest, gearChest, false), gearItem(12, gearSetsSetLegs, gearLegs, false), gearItem(13, gearSetsSetHead, gearHead, false),
	}
	wornSet := []botclient.Item{
		gearItem(chest, gearSetsSetChest, gearChest, true), gearItem(legs, gearSetsSetLegs, gearLegs, true), gearItem(head, gearSetsSetHead, gearHead, true),
	}
	mix := gearItem(14, gearSetsMixLegs, gearLegs, false)
	tests := []struct {
		name  string
		bonus float64
		items []botclient.Item
		want  []int32
	}{
		{name: "a carried set is worn whole, not the pricier legs", bonus: -1, items: slices.Concat(old, carriedSet, []botclient.Item{mix}), want: []int32{gearSetsSetChest, gearSetsSetLegs, gearSetsSetHead}},
		{name: "no set bonus: the legs that beat the set's", items: slices.Concat(old, carriedSet, []botclient.Item{mix}), want: []int32{gearSetsSetChest, gearSetsMixLegs, gearSetsSetHead}},
		{name: "a set's chest, though weaker than the worn one", bonus: -1, items: slices.Concat([]botclient.Item{gearItem(chest, gearSetsStrongShirt, gearChest, true), old[1]}, carriedSet), want: []int32{gearSetsSetChest, gearSetsSetLegs, gearSetsSetHead}},
		{name: "legs that break the set, under its bonus: kept", bonus: -1, items: append(slices.Clone(wornSet), mix)},
		{name: "legs that break the set, over its bonus: worn", bonus: -1, items: append(slices.Clone(wornSet), gearItem(14, gearSetsBigLegs, gearLegs, false)), want: []int32{gearSetsBigLegs}},
		{name: "completing the set", bonus: -1, items: []botclient.Item{wornSet[0], wornSet[1], gearItem(head, gearSetsOldHead, gearHead, true), gearItem(13, gearSetsSetHead, gearHead, false)}, want: []int32{gearSetsSetHead}},
		{name: "completing the set, with no bonus: the stronger head stays", items: []botclient.Item{wornSet[0], wornSet[1], gearItem(head, gearSetsOldHead, gearHead, true), gearItem(13, gearSetsSetHead, gearHead, false)}},
		{name: "the set's shield over a plain one, with the set", bonus: -1, items: slices.Concat(wornSet, []botclient.Item{gearItem(shield, gearSetsPlainShield, gearLHand, true), gearItem(15, gearSetsSetShield, gearLHand, false)}), want: []int32{gearSetsSetShield}},
		{name: "the set's shield kept over a better plain one", bonus: -1, items: slices.Concat(wornSet, []botclient.Item{gearItem(shield, gearSetsSetShield, gearLHand, true), gearItem(15, gearSetsPlainShield, gearLHand, false)})},
		{name: "the set's shield without the set: the plain one stays", bonus: -1, items: slices.Concat(old, []botclient.Item{gearItem(shield, gearSetsPlainShield, gearLHand, true), gearItem(15, gearSetsSetShield, gearLHand, false)})},
		{name: "a chest and legs set over a worn full armor set", bonus: -1, items: slices.Concat([]botclient.Item{gearItem(chest, gearSetsFullChest, gearFullArmor, true), gearItem(head, gearSetsFullHead, gearHead, true)}, carriedSet), want: []int32{gearSetsSetChest, gearSetsSetLegs, gearSetsSetHead}},
		{name: "a full armor set, not over a worn set worth more", bonus: -1, items: slices.Concat(wornSet, []botclient.Item{gearItem(21, gearSetsFullChest, gearFullArmor, false), gearItem(22, gearSetsFullHead, gearHead, false)})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := gearSetsBot(t, tt.bonus, tt.items...)
			if got := gearSetsWear(s, tt.items, 6); !slices.Equal(got, tt.want) {
				t.Fatalf("wore %v, want %v", got, tt.want)
			}
		})
	}
}

// gearLogged is the records a spec's brain logs, read through a handler the
// seam installs (botclient.GearLog).
type gearLogged struct{ recs []slog.Record }

func (l *gearLogged) Enabled(context.Context, slog.Level) bool { return true }
func (l *gearLogged) Handle(_ context.Context, r slog.Record) error {
	l.recs = append(l.recs, r)
	return nil
}
func (l *gearLogged) WithAttrs([]slog.Attr) slog.Handler { return l }
func (l *gearLogged) WithGroup(string) slog.Handler      { return l }

// warned reports whether the brain logged a warning.
func (l *gearLogged) warned() bool {
	return slices.ContainsFunc(l.recs, func(r slog.Record) bool { return r.Level >= slog.LevelWarn })
}

// Features: gear.
//
// TestSpecGearLoopRecorded: the two wardrobes two bots swapped chests in
// forever (#944), with the recorded pieces, classes and stats: a knight
// in the Mithril gaiters, a Bronze Helmet and a Kite Shield carrying the
// Mithril Breastplate and the Brigandine Tunic, a mystic in the Devotion
// stockings and a Leather Helmet carrying the Devotion Tunic and the Tunic
// of Knowledge. From either chest worn, the bot puts on at most one piece,
// ends in the same chest whichever it started in, writes nothing more, and
// never holds a put-back (the gear rule logs no warning).
func TestSpecGearLoopRecorded(t *testing.T) {
	const (
		legs, head, shield = int32(2), int32(3), int32(4)
		partShield         = int32(0x0100)
	)
	hz19 := []botclient.Item{
		gearItem(legs, gearSetsMithrilGaiters, gearLegs, true), gearItem(head, gearSetsBronzeHelmet, gearHead, true), gearItem(shield, gearSetsKiteShield, partShield, true),
	}
	hz23 := []botclient.Item{gearItem(legs, gearSetsDevotionSocks, gearLegs, true), gearItem(head, gearSetsLeatherHelmetLow, gearHead, true)}
	tests := []struct {
		name  string
		class int32
		rest  []botclient.Item
		a, b  int32
	}{
		{name: "the knight", class: gearClassKnight, rest: hz19, a: gearSetsMithrilPlate, b: gearSetsBrigandineTunic},
		{name: "the mystic", class: gearClassMystic, rest: hz23, a: gearSetsDevotionTunic, b: gearSetsKnowledgeTunic},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ends [2]int32
			for i, start := range [2][2]int32{{tt.a, tt.b}, {tt.b, tt.a}} {
				items := append([]botclient.Item{gearItem(1, start[0], gearChest, true), gearItem(11, start[1], gearChest, false)}, tt.rest...)
				cfg := specConfig()
				cfg.Travel = botclient.GearLoopTravel()
				var logs gearLogged
				botclient.GearLog(&cfg, &logs)
				s := newSpec(t, cfg)
				s.enter(me(tt.class, 20, 0), botclient.ItemList{Items: items},
					botclient.SkillList{Skills: []botclient.KnownSkill{{ID: gearExpertise, Level: 1, Passive: true}}})
				used := gearSetsWear(s, items, 2)
				if len(used) > 1 {
					t.Fatalf("from chest %d worn: used %v, want at most one piece", start[0], used)
				}
				if logs.warned() {
					t.Errorf("from chest %d worn: the gear rule held a put-back, want the comparison settled", start[0])
				}
				ends[i] = start[0]
				if len(used) == 1 {
					ends[i] = used[0]
				}
			}
			if ends[0] != ends[1] {
				t.Errorf("ends in chest %d from %d worn, %d from %d: want one wardrobe", ends[0], tt.a, ends[1], tt.b)
			}
		})
	}
}

// gearOtherArmorBot enters a level 40 bot of class in its Damage role over
// the OtherArmor game data (heavy pair of P. Def top and bottom), knowing Heavy
// Armor Mastery when mastery is set, with OtherArmor set to other.
func gearOtherArmorBot(t *testing.T, class int32, other, mastery bool, top, bottom float64, items []botclient.Item) *spec {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.Role = botclient.RoleDamage
	cfg.Persona.Gear.OtherArmor = other
	cfg.Travel = botclient.GearOtherArmorTravel(top, bottom)
	s := newSpec(t, cfg)
	var skills []botclient.KnownSkill
	if mastery {
		skills = append(skills, botclient.KnownSkill{ID: gearSetsHeavyMastery, Level: 1, Passive: true})
	}
	s.enter(me(class, 40, 0), botclient.ItemList{Items: items}, botclient.SkillList{Skills: skills})
	return s
}

// Features: gear.
//
// TestSpecGearOtherArmor: GearPolicy.OtherArmor (#984) lets a heavy-armor
// class wear a light pair, whole, when the character model values that
// wardrobe higher, and only then. A Gladiator in a heavy pair takes the
// carried light pair (P. Def 40 and 25) only with the flag on and only when
// its Heavy Armor Mastery's +20 P. Def, counted in heavy armor alone, does
// not carry the heavy pair past it; with the flag off it keeps heavy, and a
// shield class (the Paladin) keeps its kind. Worn the other way round the
// comparison is the same one negated: the bot goes back to a heavy pair only
// when it values higher, so it never swaps back and forth.
func TestSpecGearOtherArmor(t *testing.T) {
	light := []int32{gearSetsLightTop, gearSetsLightBottom}
	heavy := []int32{gearSetsHeavyTop, gearSetsHeavyBottom}
	tests := []struct {
		name        string
		class       int32
		other       bool
		mastery     bool
		top, bottom float64
		lightWorn   bool
		want        []int32
	}{
		{"flag off, weak heavy", gearSetsGladiator, false, true, 25, 15, false, nil},
		{"weak heavy with the mastery", gearSetsGladiator, true, true, 25, 15, false, light},
		{"heavy with the mastery", gearSetsGladiator, true, true, 30, 20, false, nil},
		{"heavy without the mastery", gearSetsGladiator, true, false, 30, 20, false, light},
		{"shield class", gearSetsPaladin, true, true, 25, 15, false, nil},
		{"light worn, weak heavy carried", gearSetsGladiator, true, true, 25, 15, true, nil},
		{"light worn, heavy carried", gearSetsGladiator, true, true, 30, 20, true, heavy},
		{"light worn, flag off, back to heavy", gearSetsGladiator, false, true, 30, 20, true, heavy},
		{"light worn, flag off, weak heavy", gearSetsGladiator, false, true, 25, 15, true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pair := func(obj int32, ids []int32, on bool) []botclient.Item {
				return []botclient.Item{gearItem(obj, ids[0], gearChest, on), gearItem(obj+1, ids[1], gearLegs, on)}
			}
			items := slices.Concat(pair(301, heavy, !tt.lightWorn), pair(311, light, tt.lightWorn))
			s := gearOtherArmorBot(t, tt.class, tt.other, tt.mastery, tt.top, tt.bottom, items)
			if got := gearSetsWear(s, items, 4); !slices.Equal(got, tt.want) {
				t.Fatalf("wore %v, want %v", got, tt.want)
			}
		})
	}
}

// gearShadowWeapon is a permanent right-hand weapon of template id, worn or
// carried.
func gearShadowWeapon(obj, id int32, worn bool) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: id, Count: 1, Equipped: worn, BodySlot: gearRHand, ManaLeft: -1}
}

// Features: gear, multisell.
//
// TestSpecGearShadowKeep: the permanent weapon a bot carries while it wears a
// shadow weapon (the rental of the multisell specs: a C shadow sword, P. Atk
// 107). One that beats the rental by its score is put on over it, a permanent
// upgrade putting the rental away; one that beats only the weapon the rental
// replaced stays carried, to be worn at its expiry. A spare shadow weapon is
// put on when none is worn and the permanent weapon is the weaker, never
// while a shadow weapon is worn (each equip after the first costs mana) nor
// over a permanent weapon that beats it.
func TestSpecGearShadowKeep(t *testing.T) {
	artisan := gearShadowWeapon(220, botclient.MultisellArtisansSword, true)
	tests := []struct {
		name  string
		items []botclient.Item
		want  []int32
	}{
		{name: "a permanent weapon that beats the rental", items: []botclient.Item{botclient.ShadowWorn(200), gearShadowWeapon(223, botclient.ShadowGreatSword, false)}, want: []int32{botclient.ShadowGreatSword}},
		{name: "a permanent weapon the rental beats: kept carried", items: []botclient.Item{botclient.ShadowWorn(200), gearShadowWeapon(222, botclient.ShadowCSword, false)}},
		{name: "a spare shadow weapon while one is worn", items: []botclient.Item{botclient.ShadowWorn(200), botclient.ShadowSpare()}},
		{name: "a spare shadow weapon over a weaker permanent one", items: []botclient.Item{artisan, botclient.ShadowSpare()}, want: []int32{botclient.ShadowSpare().TemplateID}},
		{name: "a spare shadow weapon under a better permanent one", items: []botclient.Item{gearShadowWeapon(223, botclient.ShadowGreatSword, true), botclient.ShadowSpare()}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Persona.Gear.Shadow = false
			cfg.Persona.AutoShots, cfg.Persona.Shop.Restock, cfg.Persona.Supply = false, nil, botclient.SupplyPolicy{}
			cfg.Persona.Shop.Soulshots, cfg.Persona.Shop.Spiritshots = botclient.ShotStock{}, botclient.ShotStock{}
			cfg.Travel = botclient.ShadowTravel()
			s := newSpec(t, cfg)
			s.enter(me(gearClassFighter, botclient.ShadowBand, 0), botclient.ItemList{Items: tt.items},
				botclient.SkillList{Skills: []botclient.KnownSkill{{ID: gearExpertise, Level: 2, Passive: true}}})
			if got := gearSetsWear(s, tt.items, 2); !slices.Equal(got, tt.want) {
				t.Fatalf("wore %v, want %v", got, tt.want)
			}
		})
	}
}

// gearSpotMob is a level 20 monster hitting with P. Atk pAtk, six of it a
// spot.
func gearSpotMob(npc int32, pAtk float64) datapack.Mob {
	return datapack.Mob{NPCID: npc, Level: 20, Count: 6, Combat: datapack.Combat{
		HP: 150, PAtk: pAtk, PDef: 20, MDef: 50, AtkSpd: 250, Crit: 4, STR: 40, CON: 43, DEX: 30, INT: 21, WIT: 20, MEN: 20,
	}}
}

// Features: gear, spots.
//
// TestSpecGearSetsBySpot: a bot carrying two armor sets, the STR set and the
// evasion set, wears the one its spot's monsters value higher (#1040): the STR
// set where they hit with no P. Atk, the evasion set where they hit hard.
func TestSpecGearSetsBySpot(t *testing.T) {
	tests := []struct {
		name string
		pAtk float64
		want []int32
	}{
		{"a harmless spot", 0, []int32{gearSetsStrChest, gearSetsStrLegs}},
		{"a deadly spot", 400, []int32{gearSetsEvaChest, gearSetsEvaLegs}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Persona.Role = botclient.RoleDamage
			cfg.Nav, cfg.Travel = botclient.FixtureNav(t), botclient.GearSpotSetsTravel()
			cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{
				Maker: "spot", Center: datapack.Point{X: 700}, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 6, Monsters: []datapack.Mob{gearSpotMob(90001, tt.pAtk)},
			}}, 1)
			items := []botclient.Item{
				gearItem(501, gearSetsStrChest, gearChest, false), gearItem(502, gearSetsStrLegs, gearLegs, false),
				gearItem(511, gearSetsEvaChest, gearChest, false), gearItem(512, gearSetsEvaLegs, gearLegs, false),
			}
			s := newSpec(t, cfg)
			s.enter(hunter(), botclient.ItemList{Items: items})
			// Before it has a spot the bot wears the set the reference monster
			// favours, the evasion set; at the spot it swaps to the other when
			// its monsters value that higher.
			srv := &gearSetsServer{s: s, inv: items}
			srv.wear(4)
			s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 700}})
			srv.wear(4)
			if got := srv.worn(); !slices.Equal(got, tt.want) {
				t.Fatalf("wears %v at the spot, want %v", got, tt.want)
			}
		})
	}
}
