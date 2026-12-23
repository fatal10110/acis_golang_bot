package botclient_test

// The shadow weapon's value (docs/multisell.md, "The shadow weapon"): the gear
// model values a weapon wielded the same wherever the template is listed, a
// shadow weapon (a mana Duration) as the weapon it is. A Damage bot, whose
// every weapon scores by what it does (a Support bot's weapons score alike),
// rents a shadow weapon that beats its own and no other.

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// svConfig is msConfig on the shadow game data with the character model's data
// (ShadowModelTravel), the bot in the Damage role.
func svConfig(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := msConfig(t, botclient.ShadowModelTravel())
	cfg.Persona.Role = botclient.RoleDamage
	return cfg
}

// Features: multisell, gear.
//
// A Damage bot at the shadow merchant's level and Expertise C with the adena
// for the rental rents the shadow sword (P. Atk 107) when the permanent
// weapon it has listed is the D Artisan's Sword (P. Atk 51), and not when it
// is the great C sword (130): the model values the shadow sword as a sword,
// not as bare hands.
func TestSpecShadowValueRental(t *testing.T) {
	tests := []struct {
		name   string
		weapon int32
		rents  bool
	}{
		{name: "a weaker permanent weapon", weapon: botclient.MultisellArtisansSword, rents: true},
		{name: "a better permanent weapon", weapon: botclient.ShadowGreatSword},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items := []botclient.Item{msAdena(200000), msWeapon(220, tt.weapon, true)}
			if tt.rents {
				s := msRental(t, svConfig(t), items...)
				s.msRentsTo(botclient.ShadowTax)
				s.msWant("shadow", 10*time.Second, msShadowChoose)
				return
			}
			s := newSpec(t, svConfig(t))
			s.enter(me(0, botclient.ShadowBand, 0), msExpertise(2), botclient.ItemList{Items: items},
				botclient.NPCInfo{ObjectID: botclient.ShadowMerchantObj, NPCID: botclient.ShadowMerchantNPC, Pos: botclient.Point{X: 200}})
			if !s.msSilent("shadow", 4*time.Hour) {
				t.Fatal("a rental with a permanent weapon that beats the shadow one")
			}
		})
	}
}

// Features: multisell, gear.
//
// No loop between the permanent weapon and the shadow one (the take-off guard,
// #944): of a shadow sword carried and a permanent weapon worn the gear rule
// wears the better one once and leaves it on; a worn shadow sword is not taken
// off for a permanent weapon it beats, one that beats it is put on, once, and
// the shadow sword is neither worn again nor rented again.
func TestSpecShadowValueNoLoop(t *testing.T) {
	tests := []struct {
		name  string
		items []botclient.Item
		want  []int32
	}{
		{name: "a spare shadow weapon over a weaker permanent one", items: []botclient.Item{msAdena(200000), gearShadowWeapon(220, botclient.MultisellArtisansSword, true), botclient.ShadowSpare()}, want: []int32{botclient.ShadowSpare().TemplateID}},
		{name: "a spare shadow weapon under a better permanent one", items: []botclient.Item{msAdena(200000), gearShadowWeapon(223, botclient.ShadowGreatSword, true), botclient.ShadowSpare()}},
		{name: "a worn shadow weapon over a weaker permanent one", items: []botclient.Item{msAdena(200000), botclient.ShadowWorn(200), gearShadowWeapon(220, botclient.MultisellArtisansSword, false)}},
		{name: "a worn shadow weapon under a better permanent one", items: []botclient.Item{msAdena(200000), botclient.ShadowWorn(200), gearShadowWeapon(223, botclient.ShadowGreatSword, false)}, want: []int32{botclient.ShadowGreatSword}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpec(t, svConfig(t))
			s.enter(me(gearClassFighter, botclient.ShadowBand, 0), botclient.ItemList{Items: tt.items}, msExpertise(2))
			if got := gearSetsWear(s, tt.items, 2); !slices.Equal(got, tt.want) {
				t.Fatalf("wore %v, want %v", got, tt.want)
			}
			if !s.msSilent("shadow", time.Hour) {
				t.Fatal("a rental with a shadow weapon carried or a better permanent one")
			}
		})
	}
}

// Features: combat, gear.
//
// A fighter wielding a sword casts Power Strike at the monster that hits it,
// the step a sword gates, with the permanent sword and with the shadow sword
// worn: the weapon's kind is the weapon's, not "" for a template the gear
// index does not list.
func TestSpecShadowValueWeaponGatedStep(t *testing.T) {
	const strike, wolf int32 = 3, 0x20000001
	tests := []struct {
		name string
		item botclient.Item
	}{
		{name: "a permanent sword", item: msWeapon(220, botclient.MultisellArtisansSword, true)},
		{name: "a shadow sword", item: botclient.ShadowWorn(200)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpec(t, svConfig(t))
			s.enter(me(0, botclient.ShadowBand, 0), botclient.ItemList{Items: []botclient.Item{msAdena(200000), tt.item}}, knows(strike),
				monster(wolf, 20001, botclient.Point{X: 30}))
			s.feed(hitBy(wolf)...)
			s.want(5*time.Second, "attacked", attack(wolf))
			s.feed(botclient.MyTargetSelected{ObjectID: wolf})
			rule, p := s.next(5 * time.Second)
			if cast, ok := p.(botwire.ClientRequestMagicSkillUse); !ok || cast.SkillID != strike {
				t.Fatalf("frame = rule %q %#v, want Power Strike", rule, p)
			}
		})
	}
}
