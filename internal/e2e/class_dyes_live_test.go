package e2e

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Adena the GM gives for the dyes: a Warrior's two symbols' dyes (10 each
// at Colleen's 6120) and fees (37000 each), and a Gladiator's three fees
// (87000 each) and the removal of the two first ones (a fifth of their
// fee), each with the gear floor (GearPolicy.KeepAdena 10000) and the
// trip's supplies the shop errand buys first.
const (
	firstDyesAdena  = 300000
	secondDyesAdena = 320000
)

// TestLiveClassChangeDyes takes a new human fighter through its two
// professions and their dye symbols (#178, #179, #180). Levelled to 20
// next to Talking Island's class master, it becomes a Warrior. In Gludin,
// between the dye seller and the Symbol Maker, with adena, it buys ten of
// each of its two symbols' dyes, keeping the fees, and draws both: each
// draw a SymbolAdded, its HennaInfo showing both symbols active. Levelled
// to 40 at the master, it becomes a Gladiator; back in Gludin, given its
// three symbols' dyes and fees, it removes the two first-profession
// symbols the new class leaves inactive and draws its three. Every draw is
// answered before the next goes out (drawReplies). While the bot shops and
// draws, the GM idles next to it in Gludin's crowd (#743). A class change
// cannot be undone, so every run starts from a new character; the class
// master missing at its spawn (fatal10110/acis_golang#5419) fails the
// scenario.
func TestLiveClassChangeDyes(t *testing.T) {
	t.Parallel()
	liveClassChangeDyes(t, "cd", armPresent)
}

// TestLiveClassChangeDyesHunterTown is TestLiveClassChangeDyes for the hunter with the town errands on the
// present brain (#1161): its class change and dyes errands.
func TestLiveClassChangeDyesHunterTown(t *testing.T) {
	t.Parallel()
	liveClassChangeDyes(t, "cd", armTownPresent)
}

// TestLiveClassChangeDyesNewBrain is TestLiveClassChangeDyesHunterTown on the new brain (internal/brain):
// the same persona, character, steps and assertions, a bot of its own account.
func TestLiveClassChangeDyesNewBrain(t *testing.T) {
	t.Parallel()
	liveClassChangeDyes(t, "cd", armTownNewBrain)
}

// liveClassChangeDyes is the scenario of TestLiveClassChangeDyes for a bot of arm, an account of the group
// beside the arm's suffix.
func liveClassChangeDyes(t *testing.T, group string, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &townNPCs)
	ctx := scenarioCtx(t, 30*time.Minute)
	travel := travelMap(t, tg)
	gm := enterGM(t, ctx, tg)
	masterAt(t, ctx, gm)

	account := freshAccount(tg, group+arm.suffix)
	f := runWatched(t, ctx, tg, account, botSetup{
		class: &botclient.HumanFighter,
		persona: func() botclient.Persona {
			p := arm.base()
			p.IdleChance = 0
			errandsOff(&p)
			p.ClassChange = arm.base().ClassChange
			// The flow under test, not the branch choice (#328): the
			// persona pins the line, Warrior then Gladiator.
			p.ClassChange.Builds = map[int32]int32{botclient.HumanFighter.ID: classWarrior, classWarrior: classGladiator}
			p.Dyes = arm.base().Dyes
			// The flow under test, not the model's choice of symbols
			// (dyeDraws): the persona table pins them.
			p.Dyes.Symbols = map[int32][]int32{
				classWarrior:   {symbolStr1, symbolDex1},
				classGladiator: {symbolStr3, symbolDex3, symbolStr3},
			}
			return p
		},
		brain:   withTravel(travel),
		session: arm.session,
	})
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(f.digest())
			t.Log(f.visits())
		}
	})
	recallBot(t, ctx, tg, gm, f.name)
	levelTo(t, ctx, gm, f, 20)
	becomes(t, ctx, f, classWarrior)

	gmTeleport(t, ctx, gm, gludinSymbols)
	recallBot(t, ctx, tg, gm, f.name)
	from := f.seen()
	gmOn(t, ctx, gm, f)
	gmGiveAdena(t, ctx, gm, f, firstDyesAdena)
	draws(t, ctx, f, from, []int32{symbolStr1, symbolDex1}, 0)
	for _, dye := range []int32{dyeStr1, dyeDex1} {
		if run := f.counts(dye, from); !rose(run) || run[len(run)-1] != 0 {
			t.Errorf("%s's dyes %d: %v, want bought and spent", f.name, dye, run)
		}
		if soldTemplate(f.watch.Seen(0), f.watch.Sent(), dye) {
			t.Errorf("%s sold its dyes %d before the draw", f.name, dye)
		}
	}

	// The second pass counts from before the class change, not from the
	// recall to Gludin after it: since #1310 the removals of the Warrior
	// symbols the new class leaves inactive wait for a visit to a Symbol
	// Maker, but the index taken before the class change still covers their
	// SymbolDeleted and the dyes they hand back wherever they happen (#1298),
	// which an index taken later could miss. Nothing of the first pass lies past this index:
	// draws returned on the InventoryUpdate of the last dye it drew, and
	// nothing before the class change draws or removes a symbol.
	from = f.seen()
	levelTo(t, ctx, gm, f, 40)
	masterAt(t, ctx, gm)
	recallBot(t, ctx, tg, gm, f.name)
	becomes(t, ctx, f, classGladiator)

	gmTeleport(t, ctx, gm, gludinSymbols)
	recallBot(t, ctx, tg, gm, f.name)
	gmOn(t, ctx, gm, f)
	gmGive(t, ctx, gm, f, dyeStr3, 2*dyesPerDraw)
	gmGive(t, ctx, gm, f, dyeDex3, dyesPerDraw)
	gmGiveAdena(t, ctx, gm, f, secondDyesAdena)
	draws(t, ctx, f, from, []int32{symbolStr3, symbolDex3, symbolStr3}, 2)
	// A removed symbol hands back dyesReturned of its dye.
	for _, dye := range []int32{dyeStr1, dyeDex1} {
		if run := f.counts(dye, from); slices.Max(run)-run[0] != dyesReturned {
			t.Errorf("%s's dyes %d after the removals: %v, want %d handed back", f.name, dye, run, dyesReturned)
		}
	}
}

// masterAt teleports the GM to the class master's Talking Island spawn and
// fails the test unless the master shows there, told from Roy the Cat, whose
// look it borrows, as the bot tells it (botclient.NPCInfo.Template).
func masterAt(t *testing.T, ctx context.Context, gm *GMClient) {
	t.Helper()
	if err := gm.Command(ctx, fmt.Sprintf("teleport %d %d %d", tiMaster.X, tiMaster.Y, tiMaster.Z)); err != nil {
		t.Fatal(err)
	}
	if _, err := gm.Await(ctx, EntryTimeout, func(ev botclient.Event) bool {
		n, ok := ev.(botclient.NPCInfo)
		return ok && n.Template() == classMaster
	}); err != nil {
		t.Fatalf("the class master (%d) is not at %v on this server (fatal10110/acis_golang#5419): %v", classMaster, tiMaster, err)
	}
}

// becomes waits until f's class is class.
func becomes(t *testing.T, ctx context.Context, f *farmer, class int32) {
	t.Helper()
	until(t, ctx, fmt.Sprintf("%s becomes class %d", f.name, class), func() string {
		if s := f.bot.Status(); s.ClassID != class {
			return fmt.Sprintf("class %d (rule %q)", s.ClassID, s.Rule)
		}
		return ""
	})
	t.Logf("%s is class %d at level %d", f.name, class, f.bot.Status().Level)
}

// draws waits until, since index from, f removed removals symbols and drew
// symbols in order at a Symbol Maker: a draw window, removed ones each a
// RequestHennaUnequip and a SymbolDeleted, drawn ones each a
// RequestHennaEquip and a SymbolAdded, and its last HennaInfo shows
// symbols worn, every one active; and the InventoryUpdate of the last
// draw's dye is in, which the server batches on a 333 ms tick
// (task/inventoryupdates.go), so it can trail HennaInfo and SymbolAdded.
func draws(t *testing.T, ctx context.Context, f *farmer, from int, symbols []int32, removals int) {
	t.Helper()
	until(t, ctx, fmt.Sprintf("%s draws %v", f.name, symbols), func() string {
		var window bool
		var added, deleted int
		var info *botclient.HennaInfo
		for _, s := range f.watch.Seen(from) {
			switch e := s.Event.(type) {
			case botclient.HennaEquipList:
				window = true
			case botclient.HennaInfo:
				info = &e
			case botclient.SystemMessage:
				switch e.ID {
				case msgSymbolAdded:
					added++
				case msgSymbolDeleted:
					deleted++
				}
			}
		}
		var wornIDs []int32
		active := true
		if info != nil {
			for _, w := range info.Worn {
				wornIDs = append(wornIDs, w.SymbolID)
				active = active && w.Active != 0
			}
		}
		switch {
		case !window:
			return fmt.Sprintf("no draw window (rule %q)", f.bot.Status().Rule)
		case deleted < removals:
			return fmt.Sprintf("%d of %d removed", deleted, removals)
		case added < len(symbols):
			return fmt.Sprintf("%d of %d drawn, wears %v", added, len(symbols), wornIDs)
		case !slices.Equal(wornIDs, symbols) || !active:
			return fmt.Sprintf("wears %v (all active %v)", wornIDs, active)
		}
		if r := drawReplies(f.watch.Seen(from), f.watch.Sent(), symbolDyes); len(r) > 0 && !r[len(r)-1].dye {
			return fmt.Sprintf("no InventoryUpdate of the dye of the last draw (symbol %d) yet", r[len(r)-1].symbol)
		}
		return ""
	})
	sent := f.watch.Sent()
	t.Logf("%s drew %v: %d RequestHennaEquip, %d RequestHennaUnequip", f.name, symbols,
		len(sentOf(sent, botclient.OpRequestHennaEquip)), len(sentOf(sent, botclient.OpRequestHennaUnequip)))
	replies := drawReplies(f.watch.Seen(from), sent, symbolDyes)
	var drawn []int32
	for _, r := range replies {
		drawn = append(drawn, r.symbol)
		if !r.answered() {
			t.Errorf("%s's draw of symbol %d before its next request: %+v, want its HennaInfo with the symbol active, an InventoryUpdate of its dye and SymbolAdded", f.name, r.symbol, r)
		}
	}
	if !slices.Equal(drawn, symbols) {
		t.Errorf("%s asked to draw %v, want %v one at a time", f.name, drawn, symbols)
	}
}

// symbolDyes is the dye of each symbol the scenario draws.
var symbolDyes = map[int32]int32{symbolStr1: dyeStr1, symbolDex1: dyeDex1, symbolStr3: dyeStr3, symbolDex3: dyeDex3}

// drawReply is what the server answered one RequestHennaEquip with before
// the bot's next one (network/henna.go drawHenna): info, a HennaInfo with
// the symbol worn and active; dye, an InventoryUpdate of the symbol's dye;
// added, SymbolAdded.
type drawReply struct {
	symbol           int32
	info, dye, added bool
}

func (r drawReply) answered() bool { return r.info && r.dye && r.added }

// drawReplies is, for each RequestHennaEquip in sent from the first seen
// event's on, in order, the replies seen after it and before the next
// RequestHennaEquip (Seen.SentBefore); dyes is each symbol's dye.
func drawReplies(seen []Seen, sent []Sent, dyes map[int32]int32) []drawReply {
	first := 0
	if len(seen) > 0 {
		first = seen[0].SentBefore
	}
	var reqs []int
	for i := first; i < len(sent); i++ {
		if sent[i].Op == botclient.OpRequestHennaEquip {
			reqs = append(reqs, i)
		}
	}
	replies := make([]drawReply, len(reqs))
	for k, i := range reqs {
		r := &replies[k]
		r.symbol = sent[i].Target
		next := len(sent)
		if k+1 < len(reqs) {
			next = reqs[k+1]
		}
		for _, s := range seen {
			if s.SentBefore <= i || s.SentBefore > next {
				continue
			}
			switch e := s.Event.(type) {
			case botclient.HennaInfo:
				r.info = r.info || slices.Contains(e.Worn, botclient.WornSymbol{SymbolID: r.symbol, Active: r.symbol})
			case botclient.InventoryUpdate:
				r.dye = r.dye || slices.ContainsFunc(e.Changes, func(c botclient.ItemChange) bool { return c.Item.TemplateID == dyes[r.symbol] })
			case botclient.SystemMessage:
				r.added = r.added || e.ID == msgSymbolAdded
			}
		}
	}
	return replies
}
