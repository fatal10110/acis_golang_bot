package botclient_test

// The enchant's specs (docs/new-brain.md section 2, package enchant): the
// bot enchants the gear it wears with the scrolls it carries, in town, one
// exchange at a time. The scroll's UseItem is decoded; the RequestEnchantItem
// that follows ChooseInventoryItem has no decoder in the suite and is
// compared raw with the encoder's bytes (see gearFrame).

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The enchant specs' cast: the scrolls (items.xml, crystal grade D unless
// named), the pieces the bot wears (Artisan's Sword, Salamander Mail and
// Leather Boots, all D grade), their objects and body part masks.
const (
	enchantRule = "enchant"

	scrollWeaponD        int32 = 955
	scrollArmorD         int32 = 956
	scrollWeaponBlessedD int32 = 6575
	scrollArmorBlessedD  int32 = 6576
	scrollWeaponC        int32 = 951

	enchantSword int32 = 126
	enchantMail  int32 = 396
	enchantBoots int32 = 40

	enchantSwordObj int32 = 0x30000201
	enchantMailObj  int32 = 0x30000202
	enchantBootsObj int32 = 0x30000203
	enchantScrollA  int32 = 0x30000210
	enchantScrollB  int32 = 0x30000211

	// The masks of a full-body armor and of boots.
	enchantFullArmorSlot int32 = 0x8000
	enchantFeetSlot      int32 = 0x1000

	// enchantWithin bounds the wait for the next frame of an exchange.
	enchantWithin = 30 * time.Second
	// enchantSlack is how far a back-off's end may lie from where the spec
	// counts it from: the answer's timeout (5 s) and the timer's wake.
	enchantSlack = 15 * time.Second
)

// enchantPiece is a piece the bot wears: its object, template, body part and
// enchant level.
type enchantPiece struct {
	obj, tmpl, part int32
	level           uint16
}

var (
	enchantWeapon = enchantPiece{enchantSwordObj, enchantSword, botclient.RightHandSlot, 0}
	enchantBody   = enchantPiece{enchantMailObj, enchantMail, enchantFullArmorSlot, 0}
	enchantFeet   = enchantPiece{enchantBootsObj, enchantBoots, enchantFeetSlot, 0}
)

// at is p at enchant level level.
func (p enchantPiece) at(level uint16) enchantPiece { p.level = level; return p }

// item is p worn.
func (p enchantPiece) item() botclient.Item {
	return botclient.Item{ObjectID: p.obj, TemplateID: p.tmpl, Count: 1, Equipped: true, BodySlot: p.part, Enchant: p.level}
}

// change is the InventoryUpdate showing p at its level.
func (p enchantPiece) change() botclient.InventoryUpdate {
	return botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: p.item()}}}
}

// enchantScrolls is n scrolls of template tmpl as object obj.
func enchantScrolls(obj, tmpl, n int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: tmpl, Count: n, SubCategory: 5}
}

// enchantConfig is the default persona over game data with a gatekeeper at
// gatekeeper; risk lets it enchant past the safe level.
func enchantConfig(gatekeeper botclient.Point, risk bool) botclient.BrainConfig {
	cfg := specConfig()
	cfg.Persona.Enchant.Risk = risk
	cfg.Travel = botclient.EnchantTravel(gatekeeper)
	return cfg
}

// enchantBot enters a fighter with Expertise D at the origin, wearing and
// carrying items.
func enchantBot(t *testing.T, cfg botclient.BrainConfig, items ...botclient.Item) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), botclient.ItemList{Items: items},
		botclient.SkillList{Skills: []botclient.KnownSkill{{ID: 239, Level: 1, Passive: true}}})
	return s
}

// enchantTown is where the bot stands in town: a gatekeeper within
// StoreTownRadius of the origin.
var enchantTown = botclient.Point{X: 100}

// enchantWantExchange fails the spec unless the enchant's next frame is the UseItem of
// the scroll obj, and the exchange goes on to the request for target: the
// server's ChooseInventoryItem for the scroll template tmpl is the answer
// between.
func (s *spec) enchantWantExchange(scroll, tmpl int32, target enchantPiece) {
	s.t.Helper()
	s.enchantWantChosen(scroll, tmpl)
	s.gearWantRaw(enchantRule, enchantWithin, botwire.EncodeRequestEnchantItem(target.obj))
}

// enchantWantChosen is enchantWantExchange up to the request: the scroll is
// used and the server selects it. Nothing else is sent while the answer is
// awaited.
func (s *spec) enchantWantChosen(scroll, tmpl int32) {
	s.t.Helper()
	s.gearWantUse(enchantRule, enchantWithin, scroll)
	s.gearQuiet(enchantRule, 4*time.Second)
	s.feed(botclient.ChooseInventoryItem{ScrollItemID: tmpl})
}

// enchantSucceeds is the server's answer to a request that works: the result
// and the inventory showing target one level up.
func (s *spec) enchantSucceeds(target enchantPiece) {
	s.t.Helper()
	s.feed(botclient.EnchantResult{Code: botclient.EnchantSuccess}, target.at(target.level+1).change())
}

// Features: enchant.
//
// TestSpecEnchantExchange has a bot in town enchant its weapon with a scroll:
// the scroll's UseItem, nothing while the server's selection is awaited, the
// request for the weapon once it came, and the next scroll only after the
// result and the inventory update showing the new level, whichever of the
// two comes first.
func TestSpecEnchantExchange(t *testing.T) {
	for _, tt := range []struct {
		name string
		// updateFirst has the inventory update come before the result: the
		// server flushes updates from its own ticker.
		updateFirst bool
	}{
		{name: "the result, then the update"},
		{name: "the update, then the result", updateFirst: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := enchantBot(t, enchantConfig(enchantTown, false),
				enchantWeapon.item(), enchantScrolls(enchantScrollA, scrollWeaponD, 5))
			s.enchantWantExchange(enchantScrollA, scrollWeaponD, enchantWeapon)
			s.gearQuiet(enchantRule, 4*time.Second)
			if tt.updateFirst {
				s.feed(enchantWeapon.at(1).change(), botclient.EnchantResult{Code: botclient.EnchantSuccess})
			} else {
				s.enchantSucceeds(enchantWeapon)
			}
			s.enchantWantExchange(enchantScrollA, scrollWeaponD, enchantWeapon.at(1))
		})
	}
}

// Features: enchant.
//
// TestSpecEnchantStopsAtSafeLevel has the bot enchant a piece only below the
// server's safe level (a scroll below it always succeeds): +3 for a worn
// piece, +4 for a full-body armor, whatever the scroll and the piece's level
// past it, unless the persona risks it.
func TestSpecEnchantStopsAtSafeLevel(t *testing.T) {
	for _, tt := range []struct {
		name   string
		piece  enchantPiece
		scroll int32
		risk   bool
		want   bool
	}{
		{name: "a weapon at +2", piece: enchantWeapon.at(2), scroll: scrollWeaponD, want: true},
		{name: "a weapon at +3", piece: enchantWeapon.at(3), scroll: scrollWeaponD},
		{name: "a weapon at +3, risked", piece: enchantWeapon.at(3), scroll: scrollWeaponD, risk: true, want: true},
		{name: "a weapon at +9, risked", piece: enchantWeapon.at(9), scroll: scrollWeaponD, risk: true, want: true},
		{name: "a full-body armor at +3", piece: enchantBody.at(3), scroll: scrollArmorD, want: true},
		{name: "a full-body armor at +4", piece: enchantBody.at(4), scroll: scrollArmorD},
		{name: "a full-body armor at +4, risked", piece: enchantBody.at(4), scroll: scrollArmorD, risk: true, want: true},
		{name: "boots at +2", piece: enchantFeet.at(2), scroll: scrollArmorD, want: true},
		{name: "boots at +3", piece: enchantFeet.at(3), scroll: scrollArmorD},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := enchantBot(t, enchantConfig(enchantTown, tt.risk),
				tt.piece.item(), enchantScrolls(enchantScrollA, tt.scroll, 5))
			if tt.want {
				s.enchantWantExchange(enchantScrollA, tt.scroll, tt.piece)
				return
			}
			s.gearQuiet(enchantRule, time.Minute)
		})
	}
}

// Features: enchant.
//
// TestSpecEnchantTakesThePieceInOrder has the bot enchant the weapon to its
// safe level before it takes an armor piece, with the scroll of the kind of
// the piece, then the body armor before boots that gain as much.
func TestSpecEnchantTakesThePieceInOrder(t *testing.T) {
	s := enchantBot(t, enchantConfig(enchantTown, false),
		enchantFeet.item(), enchantBody.item(), enchantWeapon.item(),
		enchantScrolls(enchantScrollA, scrollWeaponD, 20), enchantScrolls(enchantScrollB, scrollArmorD, 20))
	weapon := enchantWeapon
	for level := range uint16(3) {
		s.enchantWantExchange(enchantScrollA, scrollWeaponD, weapon.at(level))
		s.enchantSucceeds(weapon.at(level))
	}
	body := enchantBody
	for level := range uint16(4) {
		s.enchantWantExchange(enchantScrollB, scrollArmorD, body.at(level))
		s.enchantSucceeds(body.at(level))
	}
	feet := enchantFeet
	for level := range uint16(3) {
		s.enchantWantExchange(enchantScrollB, scrollArmorD, feet.at(level))
		s.enchantSucceeds(feet.at(level))
	}
	s.gearQuiet(enchantRule, time.Minute)
}

// Features: enchant.
//
// TestSpecEnchantChoosesTheScroll has the bot use a scroll of the grade and
// kind of the piece it enchants, a plain or crystal scroll before a blessed
// one, and none when it carries only scrolls that do not fit.
func TestSpecEnchantChoosesTheScroll(t *testing.T) {
	const none int32 = 0
	for _, tt := range []struct {
		name    string
		piece   enchantPiece
		scrolls []botclient.Item
		want    int32 // the template of the scroll, none for no exchange
	}{
		{
			name: "a weapon scroll for the weapon", piece: enchantWeapon, want: scrollWeaponD,
			scrolls: []botclient.Item{enchantScrolls(enchantScrollA, scrollArmorD, 5), enchantScrolls(enchantScrollB, scrollWeaponD, 5)},
		},
		{
			name: "an armor scroll for the armor", piece: enchantBody, want: scrollArmorD,
			scrolls: []botclient.Item{enchantScrolls(enchantScrollA, scrollWeaponD, 5), enchantScrolls(enchantScrollB, scrollArmorD, 5)},
		},
		{
			name: "plain before blessed", piece: enchantWeapon, want: scrollWeaponD,
			scrolls: []botclient.Item{enchantScrolls(enchantScrollA, scrollWeaponBlessedD, 5), enchantScrolls(enchantScrollB, scrollWeaponD, 5)},
		},
		{
			name: "blessed when it is all there is", piece: enchantBody, want: scrollArmorBlessedD,
			scrolls: []botclient.Item{enchantScrolls(enchantScrollA, scrollArmorBlessedD, 5)},
		},
		{name: "no weapon scroll for armor", piece: enchantBody, scrolls: []botclient.Item{enchantScrolls(enchantScrollA, scrollWeaponD, 5)}},
		{name: "no armor scroll for the weapon", piece: enchantWeapon, scrolls: []botclient.Item{enchantScrolls(enchantScrollA, scrollArmorD, 5)}},
		{name: "no scroll of a higher grade", piece: enchantWeapon, scrolls: []botclient.Item{enchantScrolls(enchantScrollA, scrollWeaponC, 5)}},
		{name: "no scroll at all", piece: enchantWeapon},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := enchantBot(t, enchantConfig(enchantTown, false), append(tt.scrolls, tt.piece.item())...)
			if tt.want == none {
				s.gearQuiet(enchantRule, time.Minute)
				return
			}
			var obj int32
			for _, sc := range tt.scrolls {
				if sc.TemplateID == tt.want {
					obj = sc.ObjectID
				}
			}
			s.enchantWantExchange(obj, tt.want, tt.piece)
		})
	}
}

// Features: enchant.
//
// TestSpecEnchantRunsOutOfScrolls has the bot stop when the last scroll of a
// stack is spent, though the piece is below its safe level.
func TestSpecEnchantRunsOutOfScrolls(t *testing.T) {
	s := enchantBot(t, enchantConfig(enchantTown, false), enchantWeapon.item(), enchantScrolls(enchantScrollA, scrollWeaponD, 1))
	s.enchantWantExchange(enchantScrollA, scrollWeaponD, enchantWeapon)
	s.feed(botclient.EnchantResult{Code: botclient.EnchantSuccess}, enchantWeapon.at(1).change(),
		botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: enchantScrolls(enchantScrollA, scrollWeaponD, 0)}}})
	s.gearQuiet(enchantRule, time.Minute)
}

// Features: enchant.
//
// TestSpecEnchantOnlyInTown has the bot start an exchange only within the
// store town radius of a gatekeeper: the server lets it enchant anywhere, and
// the bot keeps to where it is safe.
func TestSpecEnchantOnlyInTown(t *testing.T) {
	for _, tt := range []struct {
		name       string
		gatekeeper botclient.Point
		want       bool
	}{
		{name: "beside the gatekeeper", gatekeeper: botclient.Point{X: 100}, want: true},
		{name: "at the radius", gatekeeper: botclient.Point{X: botclient.StoreTownRadius}, want: true},
		{name: "past the radius", gatekeeper: botclient.Point{X: botclient.StoreTownRadius + 1}},
		{name: "far in the field", gatekeeper: botclient.Point{X: 40000, Y: 40000}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := enchantBot(t, enchantConfig(tt.gatekeeper, false), enchantWeapon.item(), enchantScrolls(enchantScrollA, scrollWeaponD, 5))
			if tt.want {
				s.enchantWantExchange(enchantScrollA, scrollWeaponD, enchantWeapon)
				return
			}
			s.gearQuiet(enchantRule, time.Minute)
		})
	}
}

// Features: enchant.
//
// TestSpecEnchantWaitsWhileBusy has the bot start no exchange while it fights
// or sits, nor after it died, and start one when it is free again.
func TestSpecEnchantWaitsWhileBusy(t *testing.T) {
	for _, tt := range []struct {
		name string
		busy botclient.Event
		free botclient.Event
	}{
		{name: "in combat", busy: botclient.AutoAttackStart{ObjectID: selfID}, free: botclient.AutoAttackStop{ObjectID: selfID}},
		{name: "dead", busy: botclient.Die{ObjectID: selfID}, free: botclient.Revive{ObjectID: selfID}},
		{name: "sitting", busy: botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting}, free: botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitStanding}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := enchantBot(t, enchantConfig(enchantTown, false), enchantWeapon.item(), enchantScrolls(enchantScrollA, scrollWeaponD, 5))
			s.feed(tt.busy)
			s.gearQuiet(enchantRule, time.Minute)
			s.feed(tt.free)
			s.enchantWantExchange(enchantScrollA, scrollWeaponD, enchantWeapon)
		})
	}
}

// Features: enchant.
//
// TestSpecEnchantBacksOff has the bot enchant nothing for the persona's
// RetryAfter after an exchange that could not finish, and start a new one
// when it has passed: a selection or a result that never comes, a selection
// the server cancelled, a result that is no success, a success the inventory
// never shows, and a piece whose level changed before the request went out
// (a scroll used then would go past the plan).
func TestSpecEnchantBacksOff(t *testing.T) {
	retry := specConfig().Persona.Enchant.RetryAfter
	for _, tt := range []struct {
		name string
		// play drives the exchange from the scroll's UseItem to the cause.
		play func(s *spec)
	}{
		{name: "no selection", play: func(s *spec) {
			s.gearWantUse(enchantRule, enchantWithin, enchantScrollA)
		}},
		{name: "no result", play: func(s *spec) {
			s.enchantWantExchange(enchantScrollA, scrollWeaponD, enchantWeapon)
		}},
		{name: "the selection cancelled", play: func(s *spec) {
			s.enchantWantChosen(enchantScrollA, scrollWeaponD)
			s.feed(botclient.EnchantResult{Code: botclient.EnchantCancelled})
		}},
		{name: "a failed enchant", play: func(s *spec) {
			s.enchantWantExchange(enchantScrollA, scrollWeaponD, enchantWeapon)
			s.feed(botclient.EnchantResult{Code: botclient.EnchantUnsuccess})
		}},
		{name: "a success the inventory does not show", play: func(s *spec) {
			s.enchantWantExchange(enchantScrollA, scrollWeaponD, enchantWeapon)
			s.feed(botclient.EnchantResult{Code: botclient.EnchantSuccess})
		}},
		{name: "the level changed before the request", play: func(s *spec) {
			s.enchantWantChosen(enchantScrollA, scrollWeaponD)
			s.feed(enchantWeapon.at(1).change())
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := enchantBot(t, enchantConfig(enchantTown, false), enchantWeapon.item(), enchantScrolls(enchantScrollA, scrollWeaponD, 5))
			tt.play(s)
			s.gearQuiet(enchantRule, retry-enchantSlack)
			s.gearWantUse(enchantRule, 2*enchantSlack, enchantScrollA)
		})
	}
}

// Features: enchant.
//
// TestSpecEnchantAnswersAGoneTarget has the bot send its request even when
// the piece left the inventory since the scroll was used: the server cancels
// the selection with an EnchantResult, where a request never sent would
// leave the scroll selected (and a logout refused).
func TestSpecEnchantAnswersAGoneTarget(t *testing.T) {
	s := enchantBot(t, enchantConfig(enchantTown, false), enchantWeapon.item(), enchantScrolls(enchantScrollA, scrollWeaponD, 5))
	s.enchantWantChosen(enchantScrollA, scrollWeaponD)
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: enchantWeapon.item()}}})
	s.gearWantRaw(enchantRule, enchantWithin, botwire.EncodeRequestEnchantItem(enchantWeapon.obj))
	s.feed(botclient.EnchantResult{Code: botclient.EnchantUnsuccess})
	s.gearQuiet(enchantRule, time.Minute)
}

// Features: enchant, gear.
//
// TestSpecEnchantWaitsForTheGear has the bot start no exchange while a piece
// it put on is awaited: the gear's UseItem goes first, and the enchant's
// scroll after the server answered it.
func TestSpecEnchantWaitsForTheGear(t *testing.T) {
	const (
		shirt      int32 = 1146 // Squire's Shirt, the chest piece worn
		betterRobe int32 = 22   // Leather Shirt, the better one carried
		shirtObj   int32 = 0x30000204
		betterObj  int32 = 0x30000205
		chest      int32 = 0x0400
	)
	worn := botclient.Item{ObjectID: shirtObj, TemplateID: shirt, Count: 1, Equipped: true, BodySlot: chest}
	better := botclient.Item{ObjectID: betterObj, TemplateID: betterRobe, Count: 1, BodySlot: chest}
	s := enchantBot(t, enchantConfig(enchantTown, false), enchantWeapon.item(), worn, better,
		enchantScrolls(enchantScrollA, scrollWeaponD, 5))
	s.gearWantUse("gear", enchantWithin, betterObj)
	s.gearQuiet(enchantRule, 4*time.Second)
	worn.Equipped, better.Equipped = false, true
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemModified, Item: worn}, {State: botclient.ItemModified, Item: better},
	}})
	s.enchantWantExchange(enchantScrollA, scrollWeaponD, enchantWeapon)
}

// Features: enchant, shop.
//
// TestSpecEnchantKeepsTheScrollsOfTheGradeItWears has the shop's sale leave
// out of the junk the enchant scrolls of a grade the bot wears: a weapon
// scroll, plain or blessed, for a worn weapon of its grade, an armor scroll
// for a worn armor piece of its grade. A scroll of another grade, or for a
// kind the bot does not wear, or a weapon it carries and does not wear, is
// junk like any other item.
func TestSpecEnchantKeepsTheScrollsOfTheGradeItWears(t *testing.T) {
	sword := botclient.Item{ObjectID: enchantSwordObj, TemplateID: enchantSword, Count: 1, Equipped: true, BodySlot: botclient.RightHandSlot}
	mail := botclient.Item{ObjectID: enchantMailObj, TemplateID: enchantMail, Count: 1, Equipped: true, BodySlot: enchantFullArmorSlot}
	spare := botclient.Item{ObjectID: enchantSwordObj, TemplateID: enchantSword, Count: 1, BodySlot: botclient.RightHandSlot}
	scroll := func(tmpl int32) botclient.Item { return enchantScrolls(enchantScrollA, tmpl, 3) }
	for _, tt := range []struct {
		name  string
		worn  []botclient.Item
		scrap botclient.Item
		kept  bool
	}{
		{"a D weapon scroll, a D weapon worn", []botclient.Item{sword}, scroll(scrollWeaponD), true},
		{"a blessed D weapon scroll, a D weapon worn", []botclient.Item{sword}, scroll(scrollWeaponBlessedD), true},
		{"a C weapon scroll, a D weapon worn", []botclient.Item{sword}, scroll(scrollWeaponC), false},
		{"a D armor scroll, only a weapon worn", []botclient.Item{sword}, scroll(scrollArmorD), false},
		{"a D armor scroll, a D armor worn", []botclient.Item{mail}, scroll(scrollArmorD), true},
		{"a D weapon scroll, only an armor worn", []botclient.Item{mail}, scroll(scrollWeaponD), false},
		{"a D weapon scroll, a D weapon carried", []botclient.Item{spare}, scroll(scrollWeaponD), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			listed := append(junk(5), tt.scrap)
			sold := listed
			if tt.kept {
				sold = junk(5)
			}
			s := newSpec(t, gmShopConfig(t))
			s.enter(me(1, 30, 0), botclient.ItemList{Items: append(slices.Concat(tt.worn, []botclient.Item{adena(5000), potions(20), spirits(100)}), listed...)},
				botclient.SkillList{Skills: []botclient.KnownSkill{{ID: gearExpertise, Level: 1, Passive: true}}}, grocerInSight)
			s.sells(listed, sold)
		})
	}
}
