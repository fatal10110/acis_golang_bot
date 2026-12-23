package e2e

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The multisell scenarios (docs/multisell.md, MS6 #891): a shadow weapon
// rented at a Giran merchant, and a dual sword exchanged at a Giran
// blacksmith from list 1001.
const (
	// multisellLevel is the level both characters are set to: past the
	// C-grade Expertise (skill 239 level 2, given by the GM) and in the
	// 46-51 band Multisell_Shadow opens list 319463002 for
	// (npc/folk_bypass.go merchantMultisell).
	multisellLevel int32 = 46
	// shadowAdena pays the dearest C shadow weapon of list 319463002
	// (102,235 Stormbringer, most at 87,600) with a castle tax up to
	// 25 % past the gear floor (KeepAdena 10000).
	shadowAdena int32 = 150000
	// shadowCheapest is the least adena a shadow weapon of list 319463002
	// takes before the castle tax (docs/multisell.md section 2).
	shadowCheapest int32 = 84500
	// crimsonSword is a D-grade one-handed sword (items/0100-0199.xml);
	// crimsonDual is the C-grade Crimson Sword*Crimson Sword list 1001
	// makes of two of them and dualCrystals Crystal D (multisell/1001.xml).
	crimsonSword int32 = 127
	crimsonDual  int32 = 2551
	dualCrystals int32 = 54
	// msgNotEnoughItems refuses a MultiSellChoose short of an ingredient
	// (multisell/multisell.go Service.Choose).
	msgNotEnoughItems int32 = 351
)

// Points of Giran (spawnlist/22_22.xml): in front of the weapon merchant
// Graham (30084, facing north), who links Multisell_Shadow from his page
// (merchant/30084.htm), and in front of the blacksmith Pushkin (30300,
// facing east, next to Rupio 30471), whose trainer page links the dual
// swords' page (trainer/30300.htm, common/duals_01.htm opens 1001).
var (
	giranGraham = botclient.Point{X: 79747, Y: 146592, Z: -3518}
	giranSmiths = botclient.Point{X: 77558, Y: 148169, Z: -3595}
)

// multisellRefused is what refuses a MultiSellChoose with a word
// (network/multisell.go requestMultiSellChoose): an ingredient short, the
// weight or the slots, a count too large. Every other refusal drops the
// list silently; the step's deadline catches the bot that gives up.
func multisellRefused(w *Watch) RefusalCheck {
	return RefusalCheck{
		From:     len(w.Sent()),
		Packet:   func(s Sent) bool { return s.Op == opcode.GameClientMultiSellChoose },
		Messages: []int32{msgNotEnoughItems, msgWeightLimitExceeded, msgSlotsFull, msgQuantityExceeded},
	}
}

// multisellErrands leaves a town bot its gear errand and multisell trips
// alone: no class master, dyes, trainer, Newbie Guide, supplies, restock
// or jewelry, nothing that spends the seeded adena or walks it away.
func multisellErrands(p *botclient.Persona) {
	// Empty tables, not nil: a nil one is the build's (Persona).
	p.ClassChange = botclient.ClassChangePolicy{Builds: map[int32]int32{}}
	p.Dyes = botclient.DyePolicy{Symbols: map[int32][]int32{}}
	p.Newbie = botclient.NewbiePolicy{}
	p.LearnSkills = map[int32][]int32{}
	p.Supply = botclient.SupplyPolicy{}
	p.Shop.Restock, p.Shop.Comfort = nil, false
	p.Gear.Jewelry = false
}

// chooses is the MultiSellChoose packets f sent of list name.
func chooses(f *farmer, name string) []Sent {
	var out []Sent
	for _, p := range sentOf(f.watch.Sent(), opcode.GameClientMultiSellChoose) {
		if p.Target == botwire.MultiSellListID(name) {
			out = append(out, p)
		}
	}
	return out
}

// shadowWorn is the template of the shadow weapon f wears, 0 for none.
func shadowWorn(f *farmer, items map[int32]datapack.Item) int32 {
	for id := range worn(inventory(f.watch.Seen(0))) {
		if strings.HasPrefix(items[id].Name, "Shadow Item") {
			return id
		}
	}
	return 0
}

// carriedBefore is how many of tmpl f's inventory showed when it sent its
// first packet of op, 0 when it sent none: the events read before it.
func carriedBefore(f *farmer, op byte, tmpl int32) int32 {
	sent := f.watch.Sent()
	at := slices.IndexFunc(sent, func(s Sent) bool { return s.Op == op })
	if at < 0 {
		return 0
	}
	var before []Seen
	for _, s := range f.watch.Seen(0) {
		if s.SentBefore <= at {
			before = append(before, s)
		}
	}
	return carriedOf(inventory(before), tmpl)
}

// TestLiveShadowRental has a level 46 Human Fighter wearing a Short Sword,
// with C-grade Expertise and GM-seeded adena, rent a C-grade shadow weapon
// from Graham in Giran and wear it (MS3 #888, D58): it talks, follows
// Multisell_Shadow to list 319463002 and chooses a row for adena alone.
// Its gear buys are off, so no permanent upgrade is near (weaponNear: the
// unit tests weigh that rule); the Short Sword it replaced stays carried.
func TestLiveShadowRental(t *testing.T) {
	t.Parallel()
	liveShadowRental(t, "shw", armPresent)
}

// TestLiveShadowRentalHunterTown is TestLiveShadowRental for the hunter with the town errands on the
// present brain (#1161): its shadow rental errand.
func TestLiveShadowRentalHunterTown(t *testing.T) {
	t.Parallel()
	liveShadowRental(t, "shw", armTownPresent)
}

// TestLiveShadowRentalNewBrain is TestLiveShadowRentalHunterTown on the new brain (internal/brain):
// the same persona, character, steps and assertions, a bot of its own account.
func TestLiveShadowRentalNewBrain(t *testing.T) {
	t.Parallel()
	liveShadowRental(t, "shw", armTownNewBrain)
}

// liveShadowRental is the scenario of TestLiveShadowRental for a bot of arm, an account of the group
// beside the arm's suffix.
func liveShadowRental(t *testing.T, group string, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	ctx := scenarioCtx(t, 15*time.Minute)
	travel, items := townData(t, tg)
	gm := enterGM(t, ctx, tg)
	acc, _ := tg.Account(group+arm.suffix, 1)
	// The strip destroys the shadow weapon an earlier run rented.
	strip(t, ctx, tg, gm, items, acc, &botclient.HumanFighter,
		stripEnd{at: giranGraham, adena: shadowAdena, level: multisellLevel}, shortSword)

	f := runTownBotOn(t, ctx, tg, acc, arm, &botclient.HumanFighter, travel, func(p *botclient.Persona) {
		multisellErrands(p)
		p.Gear.Buy = false
		if arm.persona != nil {
			// The hunter's Damage role rents no shadow weapon in this
			// scenario's state on either brain (found live: the same persona
			// in the Support role rents within a minute). The cause is the
			// gear model (#1479): buildOf reads TravelMap.gear only, so a
			// shadow weapon is valued as bare hands and never beats a
			// listed permanent weapon in the Damage role (weaponNear is
			// false here). The scenario is the rental, so the arm plays the
			// Support role, the default persona's.
			p.Role = botclient.RoleSupport
		}
	})
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("status %+v", f.bot.Status())
		}
	})
	gmOn(t, ctx, gm, f, fmt.Sprintf("skill set %d 2", expertise))
	t.Logf("%s at %v, wears %s", f.name, f.bot.Status().Position, wornNames(inventory(f.watch.Seen(0)), items))

	untilServedBy(t, ctx, f.name+" rents a shadow weapon and wears it", time.Now().Add(8*time.Minute), f.watch, multisellRefused(f.watch), func() string {
		switch {
		case len(chooses(f, "319463002")) == 0:
			return fmt.Sprintf("no MultiSellChoose of 319463002 (rule %q)", f.bot.Status().Rule)
		case shadowWorn(f, items) == 0:
			return fmt.Sprintf("wears %s (rule %q)", wornNames(inventory(f.watch.Seen(0)), items), f.bot.Status().Rule)
		}
		return ""
	})
	rented := shadowWorn(f, items)
	t.Logf("%s wears %s (%d), %d adena left", f.name, items[rented].Name, rented, f.carries(adena))
	if spent := carriedBefore(f, opcode.GameClientMultiSellChoose, adena) - f.carries(adena); spent < shadowCheapest {
		t.Errorf("%s spent %d adena, want at least %d", f.name, spent, shadowCheapest)
	}
	if f.carries(shortSword) == 0 || f.wields(shortSword) {
		t.Errorf("%s carries %d Short Swords (worn %v), want the replaced one kept unworn", f.name, f.carries(shortSword), f.wields(shortSword))
	}
	if n := len(chooses(f, "319463002")); n != 1 {
		t.Errorf("%s sent %d MultiSellChoose of 319463002, want one rental", f.name, n)
	}
}

// TestLiveDualExchange has a level 46 Gladiator with C-grade Expertise,
// two GM-given Crimson Swords and 54 Crystal D exchange them at a Giran
// blacksmith for the C-grade Crimson Sword*Crimson Sword of list 1001 and
// wear it (MS4 #889, MS5 #890): it talks, follows the trainer page's link
// to the dual swords' page and multisell 1001, and chooses the row by
// product and ingredients. The swords come after the class change, so
// the Human Fighter it is first never wears one; its shadow rental is
// off, so no rental competes with the exchange.
func TestLiveDualExchange(t *testing.T) {
	t.Parallel()
	liveDualExchange(t, "dwx", armPresent)
}

// TestLiveDualExchangeHunterTown is TestLiveDualExchange for the hunter with the town errands on the
// present brain (#1161): its dual exchange errand.
func TestLiveDualExchangeHunterTown(t *testing.T) {
	t.Parallel()
	liveDualExchange(t, "dwx", armTownPresent)
}

// TestLiveDualExchangeNewBrain is TestLiveDualExchangeHunterTown on the new brain (internal/brain):
// the same persona, character, steps and assertions, a bot of its own account.
func TestLiveDualExchangeNewBrain(t *testing.T) {
	t.Parallel()
	liveDualExchange(t, "dwx", armTownNewBrain)
}

// liveDualExchange is the scenario of TestLiveDualExchange for a bot of arm, an account of the group
// beside the arm's suffix.
func liveDualExchange(t *testing.T, group string, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	ctx := scenarioCtx(t, 15*time.Minute)
	travel, items := townData(t, tg)
	gm := enterGM(t, ctx, tg)
	acc, _ := tg.Account(group+arm.suffix, 1)
	// The strip destroys the dual and the swords an earlier run left; the
	// crystals it gives join those an earlier run did not spend.
	strip(t, ctx, tg, gm, items, acc, &botclient.HumanFighter,
		stripEnd{at: giranSmiths, level: multisellLevel, carry: map[int32]int32{crystalD: dualCrystals}})

	f := runTownBotOn(t, ctx, tg, acc, arm, &botclient.HumanFighter, travel, func(p *botclient.Persona) {
		multisellErrands(p)
		p.Gear.Shadow = false
	})
	// The class first: //set class takes its player off the grid and back
	// (network/admin_set_fields.go adminRespawn).
	gmOn(t, ctx, gm, f, fmt.Sprintf("set class %d", classGladiator))
	becomes(t, ctx, f, classGladiator)
	gmOn(t, ctx, gm, f, fmt.Sprintf("skill set %d 2", expertise))
	crystals := f.carries(crystalD)
	// One sword a give: a non-stackable give of two arrives as one when
	// the server's multiple item drop rule is off (player.createItem).
	for range 2 {
		gmOn(t, ctx, gm, f, fmt.Sprintf("give %d 1", crimsonSword))
	}
	waitForBy(t, ctx, f.name+" carries two Crimson Swords", time.Now().Add(time.Minute), func() bool { return f.carries(crimsonSword) >= 2 })
	t.Logf("%s at %v carries %d Crimson Swords and %d Crystal D, wears %s", f.name, f.bot.Status().Position,
		f.carries(crimsonSword), crystals, wornNames(inventory(f.watch.Seen(0)), items))

	untilServedBy(t, ctx, f.name+" exchanges its swords at a blacksmith and wears the dual", time.Now().Add(8*time.Minute), f.watch, multisellRefused(f.watch), func() string {
		switch {
		case len(chooses(f, "1001")) == 0:
			return fmt.Sprintf("no MultiSellChoose of 1001 (rule %q)", f.bot.Status().Rule)
		case !f.wields(crimsonDual):
			return fmt.Sprintf("wears %s, carries %d Crimson Swords and %d Crystal D (rule %q)",
				wornNames(inventory(f.watch.Seen(0)), items), f.carries(crimsonSword), f.carries(crystalD), f.bot.Status().Rule)
		}
		return ""
	})
	if n := f.carries(crimsonSword); n != 0 {
		t.Errorf("%s carries %d Crimson Swords, want both exchanged", f.name, n)
	}
	if n := f.carries(crystalD); n != crystals-dualCrystals {
		t.Errorf("%s carries %d Crystal D, want %d", f.name, n, crystals-dualCrystals)
	}
	if n := len(chooses(f, "1001")); n != 1 {
		t.Errorf("%s sent %d MultiSellChoose of 1001, want one exchange", f.name, n)
	}
}
