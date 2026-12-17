package botclient_test

// The multisell specs (docs/new-brain.md section 2, package multisell): the
// shadow weapon rental and the dual exchange of list 1001, seen from outside.
// What a visit to a merchant sends is a talk, links and MultiSellChoose
// frames; what it causes is the gear rule putting the weapon on, a rest and a
// shunned merchant.

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The messages a choice is answered with (multisell_trip.go), and the rests
// the rules take after a visit, written out so a changed constant fails a
// spec: 30 minutes after a visit that traded nothing, five after one that did.
const (
	msTraded         int32 = 1656
	msNotEnoughItems int32 = 351
	msRestNothing          = 30 * time.Minute
	msRestTraded           = 5 * time.Minute
	// msAdenaItem is adena's template.
	msAdenaItem int32 = 57
)

// msConfig is a bot with no supply or shot wants, on the game data travel.
func msConfig(t *testing.T, travel *botclient.TravelMap) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	p := &cfg.Persona
	p.AutoShots, p.Shop.Restock, p.Supply = false, nil, botclient.SupplyPolicy{}
	p.Shop.Soulshots, p.Shop.Spiritshots = botclient.ShotStock{}, botclient.ShotStock{}
	cfg.Travel, cfg.Nav = travel, botclient.FixtureNav(t)
	return cfg
}

// msAdena is n adena carried.
func msAdena(n int32) botclient.Item {
	return botclient.Item{ObjectID: 100, TemplateID: msAdenaItem, Count: n}
}

// msExpertise is the skill list of Expertise at level lvl (1 is D, 2 is C).
func msExpertise(lvl int32) botclient.SkillList {
	return botclient.SkillList{Skills: []botclient.KnownSkill{{ID: botclient.MultisellExpertise, Level: lvl, Passive: true}}}
}

// msNext is the next frame of rule within the bound: what the bot writes
// under no rule (its position reports) or another is passed over.
func (s *spec) msNext(rule string, within time.Duration) botwire.ClientPacket {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		if r, p := s.next(deadline.Sub(s.now)); r == rule {
			return p
		}
	}
}

// msWant fails the spec unless the next frame of rule within the bound is want.
func (s *spec) msWant(rule string, within time.Duration, want botwire.ClientPacket) {
	s.t.Helper()
	if got := s.msNext(rule, within); !reflect.DeepEqual(got, want) {
		s.t.Fatalf("next frame of the %s rule = %#v, want %#v", rule, got, want)
	}
}

// msSilent reports whether s plays d with no frame of rule.
func (s *spec) msSilent(rule string, d time.Duration) bool {
	s.t.Helper()
	return !s.does(d, func(r string, _ botwire.ClientPacket) bool { return r == rule })
}

// msMetered is cfg counting its give-ups in the registry returned.
func msMetered(cfg botclient.BrainConfig) (botclient.BrainConfig, *botmetrics.Registry) {
	reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: botclient.GiveUpNames()})
	cfg.Metrics = reg.NewBot()
	return cfg, reg
}

// msGiveUps are the give-ups of the errands so far (shadow and exchange), by
// errand, step and reason.
func msGiveUps(reg *botmetrics.Registry, now time.Time) map[string]uint64 {
	out := map[string]uint64{}
	for k, n := range reg.Collect(now).ErrandGiveUps {
		if (strings.HasPrefix(k, "shadow/") || strings.HasPrefix(k, "exchange/")) && n > 0 {
			out[k] = n
		}
	}
	return out
}

// msBypass is the link link of the merchant with object id obj.
func msBypass(obj int32, link string) botwire.ClientRequestBypassToServer {
	return botwire.ClientRequestBypassToServer{Command: fmt.Sprintf("npc_%d_%s", obj, link)}
}

// msVisit enters a bot of class and level carrying items, at Expertise
// grade, with the merchant obj (template npc) in sight, and plays the rule's
// walk to its page: the click, the target and the talk.
func msVisit(t *testing.T, cfg botclient.BrainConfig, rule string, self botclient.UserInfo, grade int32, obj, npc int32, items ...botclient.Item) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(self, msExpertise(grade), botclient.ItemList{Items: items},
		botclient.NPCInfo{ObjectID: obj, NPCID: npc, Pos: botclient.Point{X: 200}})
	s.msWant(rule, time.Minute, botwire.ClientAction{ObjectID: obj})
	s.feed(botclient.MyTargetSelected{ObjectID: obj})
	s.msWant(rule, time.Minute, botwire.ClientAction{ObjectID: obj})
	return s
}

// msRental is a level 42 human fighter at Expertise C carrying items, with the
// shadow merchant in sight and at its page.
func msRental(t *testing.T, cfg botclient.BrainConfig, items ...botclient.Item) *spec {
	t.Helper()
	return msVisit(t, cfg, "shadow", me(0, botclient.ShadowBand, 0), 2, botclient.ShadowMerchantObj, botclient.ShadowMerchantNPC, items...)
}

// msShadowChoose is the choice of the shadow sword's row (the second of the
// list, after the dual's), one unit.
var msShadowChoose = botwire.ClientMultiSellChoose{ListID: botwire.MultiSellListID("319463001"), EntryID: 2, Amount: 1}

// walks the rental to its choice: the Multisell_Shadow link, the band's
// page, the list shown at tax.
func (s *spec) msRentsTo(tax int32) {
	s.t.Helper()
	obj := botclient.ShadowMerchantObj
	s.feed(botclient.ShadowPage)
	s.msWant("shadow", 10*time.Second, msBypass(obj, "Multisell_Shadow"))
	s.feed(botclient.ShadowBandPage)
	s.msWant("shadow", 10*time.Second, msBypass(obj, "multisell 319463001"))
	s.feed(botclient.ShadowList(tax))
}

// Features: multisell, gear.
//
// A rental: a level 42 fighter at Expertise C wearing the D sword, with the
// adena for a shadow sword, talks to the merchant, takes the Multisell_Shadow
// link, the band's list and the sword's row, one unit by the list id's hash;
// once the sword is in the bag the gear rule wears it, and the visit does not
// come again within the rest.
func TestSpecShadowRental(t *testing.T) {
	s := msRental(t, msConfig(t, botclient.ShadowTravel()), msAdena(200000), msWeapon(220, botclient.MultisellArtisansSword, true))
	s.msRentsTo(botclient.ShadowTax)
	s.msWant("shadow", 10*time.Second, msShadowChoose)
	rented := botclient.ShadowSpare()
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemAdded, Item: rented},
		{State: botclient.ItemModified, Item: msAdena(200000 - botclient.ShadowPrice - botclient.ShadowTax)},
	}}, botclient.SystemMessage{ID: msTraded})
	s.msWant("gear", time.Minute, botwire.ClientUseItem{ObjectID: rented.ObjectID})
	if !s.msSilent("shadow", 4*time.Hour) {
		t.Fatal("a second rental with a shadow sword carried")
	}
}

// msWeapon is a permanent right-hand weapon of template id, worn or carried.
func msWeapon(obj, id int32, worn bool) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: id, Count: 1, Equipped: worn, BodySlot: 0x0080, ManaLeft: -1}
}

// Features: multisell.
//
// A visit that rents nothing ends with the merchant shunned and a rest of
// thirty minutes: a refused choice, and a castle tax that takes the shown
// price past the adena over the gear floor (no choice is sent). Both are
// counted as given up, and the merchant is visited again after the rest.
func TestSpecShadowRentalEnds(t *testing.T) {
	tests := []struct {
		name   string
		adena  int32
		tax    int32
		refuse bool
		gaveUp map[string]uint64
	}{
		{name: "refused", adena: 200000, tax: botclient.ShadowTax, refuse: true, gaveUp: map[string]uint64{"shadow/request/refused": 1}},
		{name: "the tax over the budget", adena: 100000, tax: 5000, gaveUp: map[string]uint64{"shadow/list/unaffordable": 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, reg := msMetered(msConfig(t, botclient.ShadowTravel()))
			s := msRental(t, cfg, msAdena(tt.adena), msWeapon(220, botclient.MultisellArtisansSword, true))
			s.msRentsTo(tt.tax)
			if tt.refuse {
				s.msWant("shadow", 10*time.Second, msShadowChoose)
				s.feed(botclient.SystemMessage{ID: msNotEnoughItems})
			}
			if !s.msSilent("shadow", msRestNothing-time.Minute) {
				t.Fatal("the merchant visited again within the rest")
			}
			if got := msGiveUps(reg, s.now); !maps.Equal(got, tt.gaveUp) {
				t.Fatalf("give-ups = %v, want %v", got, tt.gaveUp)
			}
			s.msWant("shadow", 12*time.Minute, botwire.ClientAction{ObjectID: botclient.ShadowMerchantObj})
		})
	}
}

// Features: multisell.
//
// A rental is due for a bot whose weapon a shadow weapon beats, and for no
// other: not with a permanent upgrade affordable, within reach or carried;
// not short of the adena the row takes past the gear floor; not with the
// policy off, at a level outside the merchant's band, or with a live shadow
// weapon held (worn with mana left, or carried), but when the worn one is due
// for renewal.
func TestSpecShadowRentalDue(t *testing.T) {
	artisan := func(worn bool) botclient.Item { return msWeapon(220, botclient.MultisellArtisansSword, worn) }
	long := func(worn bool) botclient.Item { return msWeapon(221, botclient.ShadowLongSword, worn) }
	tests := []struct {
		name  string
		items []botclient.Item
		level int32
		class int32
		off   bool // the policy off
		want  bool
	}{
		{name: "no upgrade near", items: []botclient.Item{msAdena(200000), artisan(true)}, want: true},
		{name: "an affordable upgrade", items: []botclient.Item{msAdena(1000000), long(true)}},
		{name: "an upgrade within reach", items: []botclient.Item{msAdena(400000), long(true)}},
		{name: "an upgrade carried", items: []botclient.Item{msAdena(200000), long(true), artisan(false)}},
		{name: "too few adena past the floor", items: []botclient.Item{msAdena(90000), artisan(true)}},
		{name: "past the floor", items: []botclient.Item{msAdena(97600), artisan(true)}, want: true},
		{name: "own weapon beats it", items: []botclient.Item{msAdena(200000), msWeapon(223, botclient.ShadowGreatSword, true)}},
		{name: "the policy off", items: []botclient.Item{msAdena(200000), artisan(true)}, off: true},
		{name: "under the band", items: []botclient.Item{msAdena(200000), artisan(true)}, level: 39},
		{name: "over the band", items: []botclient.Item{msAdena(200000), artisan(true)}, level: 46},
		{name: "a dual class", items: []botclient.Item{msAdena(200000)}, class: 2, want: true},
		{name: "worn, mana left", items: []botclient.Item{msAdena(200000), artisan(false), botclient.ShadowWorn(200)}},
		{name: "worn, renewal due", items: []botclient.Item{msAdena(200000), artisan(false), botclient.ShadowWorn(100)}, want: true},
		{name: "renewal carried", items: []botclient.Item{msAdena(200000), artisan(false), botclient.ShadowWorn(100), botclient.ShadowSpare()}},
		{name: "one carried unworn", items: []botclient.Item{msAdena(200000), artisan(true), botclient.ShadowSpare()}},
		{
			name: "worn, renewal due, a better permanent sword carried", want: true,
			items: []botclient.Item{msAdena(200000), artisan(false), msWeapon(222, botclient.ShadowCSword, false), botclient.ShadowWorn(100)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := msConfig(t, botclient.ShadowTravel())
			cfg.Persona.Gear.Shadow = !tt.off
			self := me(tt.class, cmp.Or(tt.level, botclient.ShadowBand), 0)
			s := newSpec(t, cfg)
			s.enter(self, msExpertise(2), botclient.ItemList{Items: tt.items},
				botclient.NPCInfo{ObjectID: botclient.ShadowMerchantObj, NPCID: botclient.ShadowMerchantNPC, Pos: botclient.Point{X: 200}})
			if got := !s.msSilent("shadow", time.Minute); got != tt.want {
				t.Fatalf("a rental visit within a minute = %v, want %v", got, tt.want)
			}
		})
	}
}

// msDual is a level 30 Gladiator at Expertise D carrying items, with
// blacksmith 30526 in sight and at the exchange's page.
func msDual(t *testing.T, cfg botclient.BrainConfig, items ...botclient.Item) *spec {
	t.Helper()
	return msVisit(t, cfg, "exchange", me(2, botclient.DualLevel, 0), 1, botclient.DualSmithObj, botclient.DualSmithNPC, items...)
}

// msDualReady carries every ingredient of the D dual: two Artisan's Swords,
// 145 Crystal D, and adena.
func msDualReady() []botclient.Item {
	return append([]botclient.Item{msAdena(100000), botclient.DualCrystalStack(botclient.DualCrystals)}, botclient.DualSwords...)
}

// msExchangesTo walks the exchange to its choice: the duals link, the list.
func (s *spec) msExchangesTo(list botclient.MultiSellList) {
	s.t.Helper()
	obj := botclient.DualSmithObj
	s.feed(botclient.DualPage)
	s.msWant("exchange", 10*time.Second, msBypass(obj, "Link common/duals_01.htm"))
	s.feed(botclient.DualLinkPage)
	s.msWant("exchange", 10*time.Second, msBypass(obj, "multisell 1001"))
	s.feed(list)
}

// msDualChoose is the choice of the D dual's row, which list 1001 shows second
// (after the C dual's): the entry id is the shown list's, one unit.
var msDualChoose = botwire.ClientMultiSellChoose{ListID: botwire.MultiSellListID("1001"), EntryID: 2, Amount: 1}

// Features: multisell, gear.
//
// An exchange: a Gladiator carrying both Artisan's Swords and the crystals of
// the D dual talks to the blacksmith, takes the duals link and the list, and
// chooses the row by the entry id the shown list gives it; once the dual is in
// the bag the gear rule wears it and the exchange is not asked again.
func TestSpecExchangeDual(t *testing.T) {
	s := msDual(t, msConfig(t, botclient.DualTravel()), msDualReady()...)
	s.msExchangesTo(botclient.DualShown(botclient.DualCrystals))
	s.msWant("exchange", 10*time.Second, msDualChoose)
	made := botclient.DualMade
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemRemoved, Item: botclient.DualSwords[0]},
		{State: botclient.ItemRemoved, Item: botclient.DualSwords[1]},
		{State: botclient.ItemRemoved, Item: botclient.DualCrystalStack(botclient.DualCrystals)},
		{State: botclient.ItemAdded, Item: made},
	}}, botclient.SystemMessage{ID: msTraded})
	s.msWant("gear", time.Minute, botwire.ClientUseItem{ObjectID: made.ObjectID})
	if !s.msSilent("exchange", 4*time.Hour) {
		t.Fatal("a second exchange with the dual carried")
	}
}

// Features: multisell.
//
// A visit that trades nothing ends with the blacksmith shunned and a rest. A
// refusal, or a list without the row, refuses the row for good (the dual is
// not planned again); a row asking more Crystal D than planned only shuns the
// blacksmith, and the exchange comes again after the rest.
func TestSpecExchangeEnds(t *testing.T) {
	tests := []struct {
		name     string
		crystals int32
		noRow    bool
		refuse   bool
		again    bool
		gaveUp   map[string]uint64
	}{
		{name: "refused", crystals: botclient.DualCrystals, refuse: true, gaveUp: map[string]uint64{"exchange/request/refused": 1}},
		{name: "no such row", crystals: botclient.DualCrystals, noRow: true, gaveUp: map[string]uint64{"exchange/list/not_offered": 1}},
		{name: "more crystals shown", crystals: botclient.DualCrystals + 1, again: true, gaveUp: map[string]uint64{"exchange/list/unaffordable": 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, reg := msMetered(msConfig(t, botclient.DualTravel()))
			s := msDual(t, cfg, append(msDualReady(), botclient.DualCrystalStack(botclient.DualCrystals+1))...)
			shown := botclient.DualShown(tt.crystals)
			if tt.noRow {
				shown.Entries = shown.Entries[:1]
			}
			s.msExchangesTo(shown)
			if tt.refuse {
				s.msWant("exchange", 10*time.Second, msDualChoose)
				s.feed(botclient.SystemMessage{ID: msNotEnoughItems})
			}
			if !s.msSilent("exchange", msRestNothing-time.Minute) {
				t.Fatal("the blacksmith visited again within the rest")
			}
			if got := msGiveUps(reg, s.now); !maps.Equal(got, tt.gaveUp) {
				t.Fatalf("give-ups = %v, want %v", got, tt.gaveUp)
			}
			if again := !s.msSilent("exchange", 12*time.Minute); again != tt.again {
				t.Fatalf("a visit after the rest = %v, want %v", again, tt.again)
			}
		})
	}
}

// Features: multisell.
//
// A choice the server drops in silence (no inventory change within the answer
// wait) talks to the blacksmith again, takes the links down to the list once
// more and chooses again, once; a second silent drop ends the visit as a
// refusal: counted, and the row is not planned again.
func TestSpecExchangeSilentDrop(t *testing.T) {
	cfg, reg := msMetered(msConfig(t, botclient.DualTravel()))
	s := msDual(t, cfg, msDualReady()...)
	s.msExchangesTo(botclient.DualShown(botclient.DualCrystals))
	s.msWant("exchange", 10*time.Second, msDualChoose)
	s.msWant("exchange", 30*time.Second, botwire.ClientAction{ObjectID: botclient.DualSmithObj})
	s.msExchangesTo(botclient.DualShown(botclient.DualCrystals))
	s.msWant("exchange", 10*time.Second, msDualChoose)
	if !s.msSilent("exchange", msRestNothing-time.Minute) {
		t.Fatal("the exchange went on after a second silent drop")
	}
	if got, want := msGiveUps(reg, s.now), map[string]uint64{"exchange/request/refused": 1}; !maps.Equal(got, want) {
		t.Fatalf("give-ups = %v, want %v", got, want)
	}
	if !s.msSilent("exchange", 12*time.Minute) {
		t.Fatal("the refused row was planned again")
	}
}
