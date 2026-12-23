package gear

import (
	"cmp"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// ErrandName is the gear errand's name in the kernel's list of errands
// (errandOrder): a counted one, the status does not name it.
const ErrandName = "gear"

// gearTimeout is how long the bot waits for an item it used to show up equipped (an
// InventoryUpdate). The server defers the use of a weapon while the bot casts
// (network/use_item_intention.go), drops the use of an item in reuse in silence
// (network/inventory.go), and answers a refusal with a system message or ActionFailed
// only. The first silent timeout of a template is retried once (errandState.retried).
const gearTimeout = 5 * time.Second

// errandState is the gear errand's state, owned by the brain's goroutine with the
// gear it sits in. What the model, the plan and the sets read (refused, ahead, plan,
// the spot) is on Gear itself.
type errandState struct {
	// obj is the item the last gear UseItem puts on, or takes off when room is set,
	// waited for until until.
	obj   int32
	until time.Time
	// room is the earring or ring template a take-off frees a side for, or the
	// template taken off for the grade penalty (overGrade).
	room int32
	// retried are the templates whose first silent gearTimeout was used again (#928),
	// for the session: a swing the server starts while its Attack is still on the way
	// defers the UseItem (use_item_intention.go tryToUseItem), and the bot's next
	// click replaces it (live_player.go clearNextIntentionLocked), so the first
	// timeout is not a refusal. The bot sees no refusal for gear, so every first
	// timeout is retried, once.
	retried map[int32]bool
	// off are the templates Rule took off for another piece, each with the stamp
	// (stamp) it was taken off at: it is not put back while that stamp holds, so a
	// comparison that flips with nothing changed costs one swap, not a loop (#944).
	off map[int32]gearStamp
	// looped are the put-backs off held, by the template held and the one worn over
	// it: each is warned of once.
	looped map[[2]int32]bool
	// fetchDue is set by a supply trip's arrival in town until the second set's
	// withdrawal is queued or found not needed (QueueSetFetch), and fetchLooked while
	// it waits for the look it started.
	fetchDue, fetchLooked bool
}

// gearStamp is what a gear take-off is held against (errandState.off): the bot's class
// and level, the spot it values its armor sets against (setSpot), and what it carries,
// worn or not (each object's template, count and enchant), so a level or class change,
// a new spot (#1040), and buying, looting, selling, enchanting, losing or spending
// anything (the shots a weapon's score counts among them, shotValues) frees it. Wearing
// and taking off change none of it. The skills it learns are not in it (#1444, the
// owner's to decide).
type gearStamp struct {
	class, level int32
	spot         int
	inv          uint64
}

// stamp is the bot's gear stamp now.
func (g *Gear) stamp() gearStamp {
	self := &g.d.World.Self
	st := gearStamp{class: self.ClassID, level: self.Level}
	if i, ok := g.setSpot(); ok {
		st.spot = i + 1
	}
	for _, it := range g.d.World.Inventory.Items {
		// An order-free sum of a mix of each object (splitmix64's).
		x := uint64(uint32(it.ObjectID))<<32 | uint64(uint32(it.TemplateID))
		x += uint64(it.Count)*0x9e3779b97f4a7c15 + uint64(uint32(it.Enchant))*0xd6e8feb86659fd93
		x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
		x = (x ^ x>>27) * 0x94d049bb133111eb
		st.inv += x ^ x>>31
	}
	return st
}

// tookOff records the worn pieces Rule takes off wearing gear gi over w
// (errandState.off): the one in its slot, the legs under full armor, the shield under a
// two-handed weapon.
func (g *Gear) tookOff(gi *botclient.GearItem, w *Worn) {
	s := slotOf(gi.Part())
	off := []Item{w[s]}
	switch gi.Part() {
	case botclient.PartFullArmor:
		off = append(off, w[slotLegs])
	case botclient.PartLRHand:
		off = append(off, w[slotShield])
	}
	var st gearStamp
	for _, it := range off {
		if it.ObjectID == 0 {
			continue
		}
		if g.run.off == nil {
			g.run.off = make(map[int32]gearStamp)
		}
		if st == (gearStamp{}) {
			st = g.stamp()
		}
		g.run.off[it.TemplateID] = st
	}
}

// heldBack reports whether carried template id is a piece Rule took off at stamp st
// (errandState.off), held back from going on again. A take-off whose stamp no longer
// holds is dropped.
func (g *Gear) heldBack(id int32, st gearStamp) bool {
	at, ok := g.run.off[id]
	if ok && at != st {
		delete(g.run.off, id)
		return false
	}
	return ok
}

// warnLoop warns, once per pair, of carried item it, gear gi, that Rule would have put
// back over w but for the take-off guard (heldBack): a comparison that flipped with
// nothing changed (#944).
func (g *Gear) warnLoop(it Item, gi *botclient.GearItem, w *Worn) {
	over := w[slotOf(gi.Part())].TemplateID
	pair := [2]int32{it.TemplateID, over}
	if g.run.looped[pair] {
		return
	}
	if g.run.looped == nil {
		g.run.looped = make(map[[2]int32]bool)
	}
	g.run.looped[pair] = true
	if g.d.Log != nil {
		g.d.Log.Warn("gear loop held: a piece the gear errand took off would go back on", "template", it.TemplateID, "over", over)
	}
}

// Sent records a gear UseItem that went out at now: the one the rule marked with its
// object, whose answer is waited for until gearTimeout. Off: nothing.
func (g *Gear) Sent(a botclient.Action, now time.Time) {
	if g != nil && a.Kind() == botclient.ActUseItem && a.Object() != 0 {
		g.run.obj, g.run.until = a.Object(), now.Add(gearTimeout)
	}
}

// InFlight reports whether a gear UseItem awaits its answer: the present brain's
// errandRunning counts it, the party's town step and the enchant read Until for the
// wait itself. Off: false.
func (g *Gear) InFlight() bool { return g != nil && g.run.obj != 0 }

// Until is when the last gear UseItem's wait ends; it stays set after the wait. The
// party's town step and the enchant start read it (a step in flight until then). Off: the
// zero time.
func (g *Gear) Until() time.Time {
	if g == nil {
		return time.Time{}
	}
	return g.run.until
}

// HeldSwing is how the weapon the bot holds swings, which sets how long a swing of its own
// lasts (World.SwingLength: the gear errand and the PvP guards wait it out): a single hit
// with no weapon, no travel map or a template the map does not know (the present
// Brain.heldSwing). The entry gives it to the world. Off: a single hit.
func (g *Gear) HeldSwing() botclient.SwingKind {
	if !g.on() || g.travel() == nil {
		return botclient.SwingKind(0)
	}
	raw := g.rawWorn()
	it := raw[slotWeapon]
	if it.ObjectID == 0 {
		return botclient.SwingKind(0)
	}
	return g.travel().Weapons()[it.TemplateID].Swing()
}

// useItem is the action that uses it, marked with its object, as the errand's UseItem.
func useItem(it Item) botclient.Action {
	a := view.UseItemAction(it)
	a.SetObject(it.ObjectID)
	return a
}

// Rule is the gear errand (rule "gear", rule 9): standing, out of combat and trade, the
// bot first takes off a piece worn above its Expertise grade while the server holds the
// grade penalty (overGrade), then uses the best (highest scoring) carried piece that
// beats the one worn in its slot (UseItem equips it), the first slot first. For an
// earring or ring with both sides worn it first uses the piece it replaces (UseItem
// takes it off, network/inventory.go toggleEquipItem), and wears the new one in the
// freed side next. A bow waits for arrows of its grade (bowWaits). One UseItem is waited
// for at a time, up to gearTimeout; a template the server leaves unequipped, or does not
// make room for, is used once more after the bot's swing, cast or posture transition
// ends (retried), and is refused for good when the server ignores that too. So each
// template is used at most twice more than it is worn: the retry is one extra UseItem
// per template per session. A piece it takes off for another is not put back while the
// bot's inventory, level and class hold (errandState.off), so no two pieces swap forever
// (#944).
//
// Pacing: one UseItem in flight at a time (gearTimeout), through the frame pacer; the
// server has no gate on equipping (network/client_ingame.go handleUseItem, only the dice
// has one). Off: nothing.
func (g *Gear) Rule(now time.Time) (botclient.Action, bool) {
	if !g.on() || g.travel() == nil {
		return botclient.Action{}, false
	}
	self := &g.d.World.Self
	// Never while moving: a weapon used during a cast's approach is toggled again on
	// arrival (use_item_intention.go), leaving the bot unarmed. Never during its own
	// swing or cast either: the server queues the toggle as the next intention
	// (tryToUseItem), and the bot's next click, a loot pick-up after the kill, replaces
	// it (live_player.go clearNextIntentionLocked), so the piece would be refused below.
	// A swing starts before the hit that sends AutoAttackStart (targeting.go
	// startLiveAutoAttack), so InCombat does not cover it (#911). Its own sit-down or
	// stand-up defers the toggle the same way (item_skill_cast.go inPostureTransition),
	// and the farm click after "rest" stands it up replaces it (#918).
	if !g.d.Persona.Gear.Equip || self.Dead || self.InCombat || self.Moving(now) || self.Swinging(now) || self.Casting(now) || self.InTransition(now) || g.d.World.Trade.Open() {
		return botclient.Action{}, false
	}
	run := &g.run
	if run.obj != 0 {
		it, ok := g.d.World.Inventory.Items[run.obj]
		switch {
		case !ok || it.Equipped == (run.room == 0):
			run.obj = 0
			if ok && it.Equipped {
				g.d.Shop.ArmedBow(it)
			}
		case now.Before(run.until):
			return botclient.Action{}, false
		default:
			// Timed out with the bot idle (the hold above): the template is planned and
			// used again once below, then refused.
			t := cmp.Or(run.room, it.TemplateID)
			if run.retried[t] {
				g.refused[t] = true
			} else {
				if run.retried == nil {
					run.retried = make(map[int32]bool)
				}
				run.retried[t] = true
			}
			run.obj = 0
		}
	}
	w := g.worn()
	if off := g.overGrade(&w); off.ObjectID != 0 {
		// Taken off for the grade penalty (#436): waited for unequipped.
		run.room = off.TemplateID
		return useItem(off), true
	}
	if it := g.shadowItem(&w); it.ObjectID != 0 {
		// The permanent weapon kept for the worn shadow weapon's expiry once it beats
		// that one, else a rented shadow weapon, or the renewal carried for the expiry of
		// the worn one (multisell's hooks). No other permanent weapon beats the kept one
		// (keptWeapon).
		run.room = 0
		return useItem(it), true
	}
	// best is the piece worn next, held the best of those the take-off guard holds back
	// (heldBack).
	var best, held Item
	var bestG, heldG botclient.GearItem
	var st gearStamp
	if len(run.off) > 0 {
		st = g.stamp()
	}
	class := g.class()
	before := func(it Item, gi *botclient.GearItem, other Item, og *botclient.GearItem) bool {
		return other.ObjectID == 0 || cmp.Or(cmp.Compare(slotOf(gi.Part()), slotOf(og.Part())), cmp.Compare(g.pieceScore(&w, og, other), g.pieceScore(&w, gi, it)), cmp.Compare(class.WeaponRank(gi.Kind()), class.WeaponRank(og.Kind())), cmp.Compare(it.ObjectID, other.ObjectID)) < 0
	}
	for _, it := range g.d.World.Inventory.Items {
		if !g.upgrade(it, &w) || view.BowWaits(g.d.World, g.travel(), it) {
			continue
		}
		gi, _ := g.gearItem(it.TemplateID)
		switch {
		case g.heldBack(it.TemplateID, st):
			if before(it, &gi, held, &heldG) {
				held, heldG = it, gi
			}
		case before(it, &gi, best, &bestG):
			best, bestG = it, gi
		}
	}
	if held.ObjectID != 0 && before(held, &heldG, best, &bestG) {
		g.warnLoop(held, &heldG, &w)
	}
	if best.ObjectID == 0 {
		return botclient.Action{}, false
	}
	g.tookOff(&bestG, &w)
	run.room = 0
	if s := slotOf(bestG.Part()); (s == slotEar || s == slotFinger) && w[s].ObjectID != 0 {
		// The server would replace the left piece of the pair (itemcontainer/inventory.go
		// equipPaired): take off the lesser.
		run.room, best = best.TemplateID, w[s]
	}
	return useItem(best), true
}

// shadowItem is the piece the rental's hooks have the errand use before the best piece
// of the bag: the permanent weapon kept over the worn shadow weapon, else the shadow
// weapon to wear. The zero Item with no rental (no hook).
func (g *Gear) shadowItem(w *Worn) Item {
	var it Item
	if h := g.d.Hooks.KeptOverShadow; h != nil {
		it = h(w)
	}
	if it.ObjectID == 0 && g.d.Hooks.ShadowToWear != nil {
		it = g.d.Hooks.ShadowToWear(w)
	}
	return it
}

// overGrade is the worn piece Rule takes off for the grade penalty, the zero Item for
// none: while the server holds the penalty, the worn armor or jewelry of a grade above
// the Expertise level with the lowest object id, else such a weapon once a carried one
// of the bot's grade replaces it (an over-grade weapon only costs accuracy, so the bot
// never fights barehanded for it). A piece the server would not take off within
// gearTimeout is left alone.
func (g *Gear) overGrade(w *Worn) Item {
	if !g.d.World.GradePenalty() {
		return Item{}
	}
	exp := g.d.World.Skills[botclient.ExpertiseSkill].Level
	var off Item
	for _, it := range g.d.World.Inventory.Items {
		gi, ok := g.gearItem(it.TemplateID)
		if !it.Equipped || !ok || gi.Grade() <= exp || g.refused[it.TemplateID] {
			continue
		}
		if slotOf(gi.Part()) == slotWeapon && !g.weaponInGrade(w) {
			continue
		}
		if off.ObjectID == 0 || it.ObjectID < off.ObjectID {
			off = it
		}
	}
	return off
}

// weaponInGrade reports whether the bot carries a weapon it would wear in an empty
// weapon slot (upgrade), which beatsPiece limits to its grade.
func (g *Gear) weaponInGrade(w *Worn) bool {
	bare := *w
	bare[slotWeapon] = Item{}
	for _, it := range g.d.World.Inventory.Items {
		if gi, ok := g.gearItem(it.TemplateID); ok && slotOf(gi.Part()) == slotWeapon && g.upgrade(it, &bare) {
			return true
		}
	}
	return false
}

// Errand returns the gear errand as the one the kernel holds (errand.Errand,
// docs/new-brain/errand.md): nil for a nil Gear, which holds none. It is a town errand
// the kernel counts and the status does not name, as the present errandRunning counts a
// gear UseItem awaiting its answer, and it holds no visit.
func (g *Gear) Errand() errand.Errand {
	if g == nil {
		return nil
	}
	return gearErrand{g: g}
}

// gearErrand is the UseItem in flight as an errand.
type gearErrand struct{ g *Gear }

func (e gearErrand) Name() string { return ErrandName }

// Active is a UseItem awaiting its answer; the wait after it is not counted (the
// present errandRunning reads obj alone).
func (e gearErrand) Active() bool { return e.g.InFlight() }

func (e gearErrand) Town() bool { return true }

func (e gearErrand) Visits() []*errand.Visit { return nil }

// Drop does nothing: the present dropTownErrands leaves the gear errand alone, a
// UseItem in flight is not an NPC visit and ends with its answer.
func (e gearErrand) Drop() {}
