package brain

import (
	"fmt"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

// The kernel's rule file (docs/new-brain.md sections 3 and 4): the rule
// table as one list of names, the calls before the first rule and the two
// filters in the order they run, the store's table, and decide, which runs
// them. A feature supplies the rows, calls and filters that are its own, in
// its wire call, under the names listed here; the lists give the order and
// no feature's wiring order can change it. A feature that is off supplies
// nothing, so a brain's table holds only the rows of its features, and a
// slot nobody fills is skipped: the order holds for any set of features.
//
// The names are the present brain's (internal/botclient/rules.go): rule
// names are public (the panel, the metrics, the live scenarios), so they and
// the rule a frame is attributed to do not change where the behavior does not
// (docs/composition.md, NB4). The tables have no "always" flag: the rows of
// the present table that run whatever the persona names ("command", "stay",
// "duel", "siege leave", "store") and its stops are the feature table's
// choice (docs/new-brain.md, "A feature that is off"): the entry of their
// feature supplies them in its always part, which runs for every set. A row
// of a feature that is off is absent otherwise, as every handler of it is.

// tableRow is a row of a table's list: its name and the feature that owns it.
type tableRow struct {
	name    string
	feature botclient.Feature
}

// rule is a row a feature supplies for a name of a table.
type rule struct {
	// run reports whether the rule matched; a matching rule ends the
	// decision even when it sends nothing.
	run func(now time.Time) (botclient.Action, bool)
	// stop gives back what the rule holds in a registry shared with other
	// bots (a spot, a store place, a party claim, a craft board entry) when
	// Run ends. Only a row of the play table has one.
	stop func()
}

// namedRule is a supplied row with its name, in its table's order.
type namedRule struct {
	name string
	rule
	// step is the step of the late-wakeup line the row runs in, and last
	// says the step ends with it.
	step string
	last bool
}

// skipSet is a set of rule names a filter skips at a decision.
type skipSet []string

func (s skipSet) has(name string) bool { return slices.Contains(s, name) }

// NewRuleNames are the rows of the play table the present brain has no rule for
// (botclient.RuleNames), which the metrics count by beside its names.
func NewRuleNames() []string { return []string{"leave"} }

// playTable is the order of the rules, first match wins. "heal" is rule 3's heal of
// the party, ahead of fighting so a support in combat still heals;
// "servitor" heals the bot's servitor and gives it the orders no fight
// step gives (the guard, a stop off a target the bot dropped;
// servitor_orders.go), after the bot's own survival and the party's heals,
// before any new fight; "summon" summons the servitor out of combat after
// "rest", so the bot summons rested, and ahead of "rebuff", whose servitor
// buffs then go on it (servitor_upkeep.go);
// "raise" raises a dead member of the bot's party (any party, #943) out of
// combat, by a raise skill or, with no raise skill, a resurrection scroll
// (ruleRaise), right after "heal" so a living member's heal goes first;
// "leave" gets a bot raised where it fell clear of the monsters there (#1701),
// and a member after a leader that recalled without it (#1732),
// after "raise" so it raises first and ahead of every fight rule; it is the new
// brain's alone (NewRuleNames);
// "assist" (a monster hitting a party mate, then the leader's target),
// "classchange" (the class master, ahead
// of the trainer so the new class learns its skills there), "train" (the
// trainer), "gear" (wearing
// better gear, ahead of the shop so a bought piece is worn before the next
// sale), "market" (other players' sell stores, ahead of the shop so a
// store's cheaper offer is taken first), "shop" (a merchant's buy and sell windows), "dyes" (drawing the
// dye symbols at a Symbol Maker, after the shop that buys their dyes), "warehouse" (the clan
// warehouse errand), "member" (settling a clan member's warehouse visit
// with the craft board; it never takes the turn), "recipe" (recipe learning), "craft" (the clan
// crafter's cycle, after the two errands that run its warehouse requests and
// its recipe scrolls; it holds the turn while a cycle runs), "pull" (a Damage member's
// fight with a monster near its leader, ahead of "follow" so its slot is
// where it pulls from), "follow" (the slot behind the party leader), "newbie" (the Newbie Guide's buffs), "travel"
// (a gatekeeper trip to a spot out of walking reach), "spot" (getting to the
// farming spot) and "farm" (attacking a monster there) are rule 9 errands,
// ahead of the persona's goal: a party member defends its mates and assists
// its leader, visits its trainer, pulls when it is a Damage member, then
// follows instead of farming. "loot" is rule 8, after the
// rebuff and ahead of every errand. "valuables" runs a merchant's
// look at its private warehouse and its valuables rounds, holding the turn
// while one runs (docs/valuables/round.md), after "loot" and ahead of
// "store". "store" is the merchant's private store:
// it opens where the bot stands, ahead of every errand that would walk it
// away, and puts the bot in store mode (storeRules). "command" sends what a
// GM's whispered command asks for (a reply, a party withdrawal), and "stay"
// holds a bot a GM told to stay, ahead of looting and every errand that
// would move it. "chat" whispers a delayed reply to a player's whisper
// (ChatPolicy), after the flee and heal rules so it never delays one; a
// due reply waits for them. "announce" says the queued craft order lines
// (answers and finished GM orders) in turn, after "chat". "party" sends a lead
// bot's invitations and oustings and a join bot's handover after
// "announce", ahead of every errand (docs/parties/leader.md). "channel" asks
// for the bot's command channel's parties and members right after it, so
// MayFight's rule 2 knows them before a fight (channel.go). "leader" handles a dead or lost leader ahead of
// following it. The shot toggle is set-up, not a plan rule: it runs once
// per shot template carried, ahead of the fight it serves, after the flee
// rules so it never delays one. "buffpotion" drinks the build's buff potion
// at the farming spot out of combat, after the rebuff so a support's buff
// lands first. "recover" reads a Scroll: Recovery out of combat while the
// bot has a death penalty level, anywhere: lifting the penalty comes first
// (#491), so it goes ahead of "rest", "rebuff", "buffpotion" and every
// errand, behind only the death, command, chat, party, fight and
// overweight rules. "supply" is the farmer's trip home to restock (D16),
// after the errands that already serve it and ahead of following and
// farming;
// "escape" holds every rule after it while its Scroll of Escape's recall
// runs, after "critical" so a potion still goes down. "enchant" uses the
// enchant scrolls on the worn gear in town, after the errands that wear,
// buy and draw and ahead of every rule that would walk the bot out of town.
// "sweep" casts Sweeper on a corpse the bot spoiled while its sweep window
// lasts, right after "outnumbered" so only the critical, escape, heal,
// outnumbered and flee rules go first, and ahead of "loot". "duel" fights
// the duel opponent and holds every rule after it while the duel is on
// (ruleDuel), after "raise", and declines a challenge the persona takes no
// duels for. "guard" stops a fight the guards against accidental karma
// forbid (pvp_guards.go): an Esc for the bot's own cast in its window and a
// disengage move, right after "escape" so only the critical and escape
// rules go first. "overweight" drops what an immobile bot
// carries (#488) ahead of "attacked", since a drop needs no move and an
// attacker the bot cannot reach at speed 0 would hold it in the fight; it
// gives way to the fight while the drop gate is closed. "overweight hold"
// then holds "rest", whose regeneration the immobile band cuts to a tenth,
// and every errand, trip and farming rule until the bot has shed.
// "arena fight", "hunt" and "challenge" find fights (pvp_finding.go,
// pvp_arena.go, docs/pvp/finding.md): arena targets on an arena trip,
// flagged players of its tier and duel challenges, after the rest and
// buff rules so it starts them rested and buffed. "arena" is the arena
// trip, an errand right after "supply"; "arena leave" its leave, ahead
// of "attacked" so no attack starts the fight it stops again. "party
// buff" and "party fight" are party PvP (pvp_party.go, docs/pvp/party.md):
// the PvP self buffs against the party's enemy set, after "duel" so a duel
// holds them, and the fight against the party's enemy (the enemy healer
// first), right after "sweep": "outnumbered" leaves its target to it once
// past its flee, and it goes ahead of "attacked" and "assist".
// "combat rebuff" renews a buffer's kit buffs between swings in a long
// fight, ahead of "attacked" (which holds every turn in combat) and only
// while nothing hits it; "buff reach" walks a buffer to a member out of its
// buffs' reach, right after "rebuff"; the errands marked stays wait while a
// buffer stays with its bot party (party_buffer.go, #949).
// "olympiad" is MayFight rule 0's fight, right after "duel"; "olympiad
// wait" holds every rule after the rest and buff rules in an Olympiad match
// and on its waiting list; "olympiad entry" is the registration errand
// (pvp_olympiad.go, docs/pvp/olympiad.md).
var playTable = []tableRow{
	{"dead", botclient.FeatureDeath},
	{"prompt", botclient.FeaturePrompts},
	{"command", botclient.FeaturePanelOrders},
	{"critical", botclient.FeatureCombat},
	{"escape", botclient.FeatureSupplyTrip},
	{"guard", botclient.FeaturePvPGuards},
	{"heal", botclient.FeatureCombat},
	{"servitor", botclient.FeatureServitor},
	{"raise", botclient.FeatureParty},
	{"leave", botclient.FeatureDeath},
	{"duel", botclient.FeatureDuels},
	{"olympiad", botclient.FeatureOlympiad},
	{"party buff", botclient.FeaturePartyPvP},
	{"outnumbered", botclient.FeatureCombat},
	{"sweep", botclient.FeatureSpoil},
	{"corpse", botclient.FeatureCorpseCasts},
	{"party fight", botclient.FeaturePartyPvP},
	{"chat", botclient.FeatureChat},
	{"announce", botclient.FeatureCrafting},
	{"party", botclient.FeatureParty},
	{"channel", botclient.FeatureParty},
	{"shots", botclient.FeatureShots},
	{"overweight", botclient.FeatureLoot},
	{"arena leave", botclient.FeatureArena},
	{"combat rebuff", botclient.FeaturePartyBuffer},
	{"attacked", botclient.FeatureCombat},
	{"siege leave", botclient.FeatureSiege},
	{"overweight hold", botclient.FeatureLoot},
	{"recover", botclient.FeatureDeathPenalty},
	{"rest", botclient.FeatureRest},
	{"summon", botclient.FeatureServitor},
	{"rebuff", botclient.FeatureBuffs},
	{"buff reach", botclient.FeaturePartyBuffer},
	{"buffpotion", botclient.FeatureBuffs},
	{"olympiad wait", botclient.FeatureOlympiad},
	{"arena fight", botclient.FeatureArena},
	{"siege fight", botclient.FeatureSiege},
	{"siege", botclient.FeatureSiege},
	{"hunt", botclient.FeaturePlayerHunting},
	{"challenge", botclient.FeaturePlayerHunting},
	{"rooms", botclient.FeaturePartyRooms},
	{"stay", botclient.FeaturePanelOrders},
	{"loot", botclient.FeatureLoot},
	{"valuables", botclient.FeatureValuables},
	{"store", botclient.FeatureStore},
	{"assist", botclient.FeatureParty},
	{"classchange", botclient.FeatureClassChange},
	{"olympiad entry", botclient.FeatureOlympiad},
	{"train", botclient.FeatureTraining},
	{"gear", botclient.FeatureGear},
	{"market", botclient.FeatureMarket},
	{"shop", botclient.FeatureShop},
	{"shadow", botclient.FeatureMultisell},
	{"exchange", botclient.FeatureMultisell},
	{"dyes", botclient.FeatureDyes},
	{"warehouse", botclient.FeatureWarehouse},
	{"enchant", botclient.FeatureEnchant},
	{"member", botclient.FeatureClanMember},
	{"recipe", botclient.FeatureCrafting},
	{"craft", botclient.FeatureCrafting},
	{"workshop", botclient.FeatureWorkshop},
	{"handover", botclient.FeatureTrade},
	{"supply", botclient.FeatureSupplyTrip},
	{"arena", botclient.FeatureArena},
	{"fare", botclient.FeatureParty},
	{"craftgive", botclient.FeatureParty},
	{"leader", botclient.FeatureParty},
	{"pull", botclient.FeatureParty},
	{"follow", botclient.FeatureParty},
	{"newbie", botclient.FeatureNewbieGuide},
	{"signs", botclient.FeatureSevenSigns},
	{"travel", botclient.FeatureGatekeeperTrip},
	{"spot", botclient.FeatureSpots},
	{"farm", botclient.FeatureFarming},
	{"goal", botclient.FeatureGoal},
	{"idle", botclient.FeatureIdle},
}

// storeTable replaces the play table in store mode: the bot opens its store
// and stays seated in it, watching for it to close. Every name is also a
// name of playTable (its rows are the same rules but "handover", whose row
// answers the store's handover). The filters skip rows of the play table
// only: a store row has no flag, so "handover" stays in a karma bot's store.
var storeTable = []tableRow{
	{"dead", botclient.FeatureDeath},
	{"prompt", botclient.FeaturePrompts},
	{"command", botclient.FeaturePanelOrders},
	{"chat", botclient.FeatureChat},
	{"handover", botclient.FeatureTrade},
	{"store", botclient.FeatureStore},
}

// karmaRows are the rows a bot with karma skips (docs/pvp/karma.md, "With
// karma"): its duels (a karma player cannot duel) and arena trips, and every
// errand that takes it to a town NPC or a gatekeeper, who refuse it
// (folk_bypass.go, players.properties KarmaPlayerCanShop, CanUseGK). Its
// hunts are the hunt's own gate. The kernel's karma filter returns them while
// the bot's karma is above 0.
var karmaRows = skipSet{
	"challenge", "valuables", "classchange", "train", "gear", "market", "shop", "shadow",
	"exchange", "dyes", "warehouse", "member", "recipe", "workshop", "handover", "supply",
	"arena", "newbie", "signs", "travel",
}

// staysRows are the errands a buffer staying with its bot party skips
// (#949): one that would walk it away from the party farming out of town. One
// under way finishes. A member of a player's party skips them too once its
// leader left its town (#941). The party's filters return them.
var staysRows = skipSet{
	"train", "gear", "market", "shop", "shadow", "exchange", "dyes", "warehouse", "newbie",
	"signs",
}

// belowRows are the rows below "follow" whose errand is a visit that holds a member
// of a player's party in its leader's town (party.BelowHold): they are kept from the
// turn while one of those visits is under way, but the visit's own row, so that the
// member neither wanders off nor starts another visit while the visit gives up. The
// party's filter returns them.
var belowRows = skipSet{"newbie", "signs", "travel", "spot", "farm", "goal", "idle"}

// wakeBefore are the calls of wake before the decision's own, in the order
// they run: the party claim's tidy, the order's resolve, and the walk's
// question cleared.
var wakeBefore = []string{"tidyPartyClaim", "resolveOrder", "walkAsked"}

// beforeFirstRule are the calls decide makes before its first rule, in
// today's order (docs/brain-orders.md, "decide"), and the filters, each
// returning the rows it skips, in the place they are computed. The table is
// chosen before the first of them. Three orders matter and all hold here: the
// join trip ends before the trip to the leader goes, both filters are computed
// before any row runs, and the player-town filter always runs (it does its
// upkeep) whatever the buffer's one says.
var beforeFirstRule = []beforeSlot{
	{name: "projectTick"},
	{name: "syncValuables"},
	{name: "endStaleRound"},
	{name: "listingsTick"},
	{name: "chainTick", step: "wake..chainTick"},
	{name: "demandTick", step: "demandTick"},
	{name: "summonGate"},
	{name: "karmaTick"},
	{name: "groundLogTick"},
	{name: "endJoinTrip"},
	{name: "partyStrandTick"},
	{name: "carryTick"},
	{name: "purseTick"},
	{name: "keeperTick", step: "summonGate..keeperTick"},
	{name: "headBackTick"},
	{name: "handoverTick"},
	{name: "karma", filter: true},
	{name: "bufferStays", filter: true},
	{name: "playerTown", filter: true},
	{name: "tripToBotLeader", step: "headBackTick..tripToBotLeader"},
}

// beforeSlot is a slot of beforeFirstRule: a call, or a filter that returns a
// skip set.
type beforeSlot struct {
	name   string
	filter bool
	// step, when set, names the step of the late-wakeup line that ends with
	// this slot.
	step string
}

// rowSteps cut the play table into the steps of the late-wakeup line: each
// runs from the row after the one before it to its last row.
var rowSteps = []struct{ last, step string }{
	{"corpse", "rows dead..corpse"},
	{"rebuff", "rows party fight..rebuff"},
	{"loot", "rows buff reach..loot"},
	{"idle", "rows valuables..idle"},
}

// wakeAfter are the calls after the rules, in today's order: the entry
// settled, the decision published as a fact, the trail's record of the rule,
// the death's stand check, the rule counted in the metrics, the status
// published. "decision" and "ruleMetric" are the kernel's own; the others are
// supplied by the features that own them, and take the rule that holds and
// the action it sends.
var wakeAfter = []string{"entrySettled", "decision", "trailRuled", "standDieCheck", "ruleMetric", "publishStatus"}

// kernelSlots are the slots the kernel fills itself: a feature cannot.
var kernelSlots = []string{"karma", "decision", "ruleMetric"}

// slotSet is the entries supplied for the slots of one list, by name.
type slotSet[F any] map[string]F

// put records f under name, which must be in valid, not a kernel's slot and
// not filled yet. A violation is a wiring error of the program, found by the
// first test that builds the brain, so it panics.
func (s *slotSet[F]) put(what string, valid []string, name string, f F) {
	if !slices.Contains(valid, name) {
		panic(fmt.Sprintf("brain: %s %q is not in the list", what, name))
	}
	if slices.Contains(kernelSlots, name) {
		panic(fmt.Sprintf("brain: %s %q is the kernel's own", what, name))
	}
	s.set(what, name, f)
}

func (s *slotSet[F]) set(what, name string, f F) {
	if *s == nil {
		*s = make(slotSet[F])
	}
	if _, dup := (*s)[name]; dup {
		panic(fmt.Sprintf("brain: %s %q is supplied twice", what, name))
	}
	(*s)[name] = f
}

// ruleTable is what the features supplied for the rule file and the table
// decide runs. The brain's goroutine owns it: features fill it in their wire
// calls and decide reads it, and nothing else touches it.
type ruleTable struct {
	play, store         map[string]rule
	calls               slotSet[func(now time.Time)]
	filters             slotSet[func(now time.Time) skipSet]
	afters              slotSet[func(rule string, a botclient.Action, now time.Time)]
	storeFact           *facts.Store
	playRows, storeRows []namedRule
	// stopOnly are the stop calls supplied for a name of the play table
	// without its row (supplyStop), by name.
	stopOnly map[string]func()
	// always is the feature whose always part runs (wire), zero for none: the
	// rows, stops and store fact it supplies need no feature of the persona's
	// set, only that one, and nothing else may be supplied.
	always botclient.Feature

	// decision is the fact of the last decision: the rule that holds and
	// whether the buffer's filter skips it.
	decision facts.Decision
}

// supplyRule supplies the row of the play table named name, which feature f
// owns: it panics for a name not in the table, another feature's name, a
// second row for a name, or a feature the persona does not name.
func (b *Brain) supplyRule(f botclient.Feature, name string, r rule) {
	b.supply("play", playTable, f, name, r, &b.rules.play)
}

// supplyStoreRule supplies the row of the store table named name; a store
// row has no stop.
func (b *Brain) supplyStoreRule(f botclient.Feature, name string, r rule) {
	if r.stop != nil {
		panic(fmt.Sprintf("brain: the store row %q has a stop; only the play table's rows have", name))
	}
	b.supply("store", storeTable, f, name, r, &b.rules.store)
}

func (b *Brain) supply(which string, list []tableRow, f botclient.Feature, name string, r rule, into *map[string]rule) {
	i := slices.IndexFunc(list, func(row tableRow) bool { return row.name == name })
	switch {
	case i < 0:
		panic(fmt.Sprintf("brain: %q is not a row of the %s table", name, which))
	case list[i].feature != f:
		panic(fmt.Sprintf("brain: the %s row %q belongs to %s, not %s", which, name, list[i].feature, f))
	case b.rules.always != 0 && f != b.rules.always:
		panic(fmt.Sprintf("brain: the %s row %q is supplied for %s in the always part of %s", which, name, f, b.rules.always))
	case !b.cfg.Persona.Has(f) && b.rules.always == 0:
		panic(fmt.Sprintf("brain: the %s row %q is supplied for %s, which the persona does not name", which, name, f))
	case r.run == nil:
		panic(fmt.Sprintf("brain: the %s row %q has no run", which, name))
	}
	if *into == nil {
		*into = make(map[string]rule)
	}
	if _, dup := (*into)[name]; dup {
		panic(fmt.Sprintf("brain: the %s row %q is supplied twice", which, name))
	}
	(*into)[name] = r
}

// supplyStop supplies the stop call of the play table's row named name, which
// feature f owns, for a feature whose row is absent (it is off) but whose
// registry the brain must still give back, as the present brain does for
// every row whatever the persona holds. It panics for what supplyRule does,
// and for a nil stop or a name that has a stop already; a row that is
// supplied with a stop of its own and has a stop-only call too panics when
// the rules are linked.
func (b *Brain) supplyStop(f botclient.Feature, name string, stop func()) {
	i := slices.IndexFunc(playTable, func(row tableRow) bool { return row.name == name })
	switch {
	case i < 0:
		panic(fmt.Sprintf("brain: %q is not a row of the play table", name))
	case playTable[i].feature != f:
		panic(fmt.Sprintf("brain: the play row %q belongs to %s, not %s", name, playTable[i].feature, f))
	case b.rules.always != 0 && f != b.rules.always:
		panic(fmt.Sprintf("brain: the stop of the play row %q is supplied for %s in the always part of %s", name, f, b.rules.always))
	case !b.cfg.Persona.Has(f) && b.rules.always == 0:
		panic(fmt.Sprintf("brain: the stop of the play row %q is supplied for %s, which the persona does not name", name, f))
	case stop == nil:
		panic(fmt.Sprintf("brain: the stop of the play row %q is nil", name))
	}
	if _, dup := b.rules.stopOnly[name]; dup {
		panic(fmt.Sprintf("brain: the stop of the play row %q is supplied twice", name))
	}
	if b.rules.stopOnly == nil {
		b.rules.stopOnly = make(map[string]func())
	}
	b.rules.stopOnly[name] = stop
}

// gated panics when a feature's always part supplies what only a feature the
// persona names may: the always part holds rows and stops.
func (b *Brain) gated(what string) {
	if b.rules.always != 0 {
		panic(fmt.Sprintf("brain: %s is supplied in an always part, which holds rows, stops and the store fact only", what))
	}
}

// supplyCall supplies the call of the slot named name of wakeBefore or
// beforeFirstRule.
func (b *Brain) supplyCall(name string, f func(now time.Time)) {
	b.gated("the call " + name)
	valid := slices.Clone(wakeBefore)
	for _, s := range beforeFirstRule {
		if !s.filter {
			valid = append(valid, s.name)
		}
	}
	b.rules.calls.put("call", valid, name, f)
}

// supplyFilter supplies the filter named name of beforeFirstRule: it runs at
// every decision in its place and returns the rows to skip.
func (b *Brain) supplyFilter(name string, f func(now time.Time) skipSet) {
	b.gated("the filter " + name)
	var valid []string
	for _, s := range beforeFirstRule {
		if s.filter {
			valid = append(valid, s.name)
		}
	}
	b.rules.filters.put("filter", valid, name, f)
}

// supplyAfter supplies the call named name of wakeAfter.
func (b *Brain) supplyAfter(name string, f func(rule string, a botclient.Action, now time.Time)) {
	b.gated("the after call " + name)
	b.rules.afters.put("after call", wakeAfter, name, f)
}

// supplyStoreFact gives decide the store's fact, which it reads to choose the
// table: a pointer the store feature owns and writes on the brain's
// goroutine. A brain without the feature has none, and reads only the
// world's store type.
func (b *Brain) supplyStoreFact(s *facts.Store) {
	if a := b.rules.always; a != 0 && a != botclient.FeatureStore {
		panic(fmt.Sprintf("brain: the store fact is supplied in the always part of %s", a))
	}
	if b.rules.storeFact != nil {
		panic("brain: the store fact is supplied twice")
	}
	b.rules.storeFact = s
}

// linkRules is what the constructor runs after the features wired: it fills
// the kernel's own slots, orders the supplied rows by the lists, and sets the
// decision and the stop column.
func (b *Brain) linkRules() {
	t := &b.rules
	t.filters.set("filter", "karma", func(time.Time) skipSet {
		if b.world.Self.Karma > 0 {
			return karmaRows
		}
		return nil
	})
	t.afters.set("after call", "decision", func(rule string, _ botclient.Action, _ time.Time) {
		b.decided = rule
		t.decision = facts.Decision{Rule: rule, Stays: staysRows.has(rule)}
	})
	t.afters.set("after call", "ruleMetric", func(rule string, _ botclient.Action, _ time.Time) {
		b.metrics.Rule(b.cfg.Preset(), rule)
	})
	t.playRows = ordered(playTable, t.play)
	t.storeRows = ordered(storeTable, t.store)
	setSteps(t.playRows, t.storeRows)
	// The stop column runs in the table's order, whatever order the features
	// wired in: a row's own stop, or the stop supplied without its row.
	for _, row := range playTable {
		only, hasOnly := t.stopOnly[row.name]
		stop := t.play[row.name].stop
		switch {
		case hasOnly && stop != nil:
			panic(fmt.Sprintf("brain: the play row %q has a stop of its own and a stop supplied apart", row.name))
		case hasOnly:
			stop = only
		}
		if stop != nil {
			b.stops = append(b.stops, stop)
		}
	}
	b.decide = b.decideRules
}

// ordered returns the supplied rows in the order of list.
func ordered(list []tableRow, supplied map[string]rule) []namedRule {
	var rows []namedRule
	for _, row := range list {
		if r, ok := supplied[row.name]; ok {
			rows = append(rows, namedRule{name: row.name, rule: r})
		}
	}
	return rows
}

// setSteps names the step of each supplied row: the play table's by rowSteps,
// whether or not the rows that bound a step are supplied, and the store's rows
// as one.
func setSteps(play, store []namedRule) {
	next, i := 0, 0
	for _, row := range playTable {
		if next < len(play) && play[next].name == row.name {
			play[next].step = rowSteps[i].step
			next++
		}
		if row.name == rowSteps[i].last {
			if next > 0 && play[next-1].step == rowSteps[i].step {
				play[next-1].last = true
			}
			i = min(i+1, len(rowSteps)-1)
		}
	}
	for j := range store {
		store[j].step, store[j].last = stepStore, j == len(store)-1
	}
}

// decideRules is the decision body (Brain.decide): the calls of wake before
// it, the table chosen from the store fact, the calls before the first rule
// and the filters, the rules with the first match winning, and the calls
// after. It returns the rule that holds ("" for none) and the action it sends.
func (b *Brain) decideRules(now time.Time) (string, botclient.Action) {
	t := &b.rules
	for _, name := range wakeBefore {
		if f := t.calls[name]; f != nil {
			f(now)
		}
	}
	rows, stored := t.playRows, false
	if t.storeFact != nil && t.storeFact.Active || b.world.Self.StoreType != 0 {
		rows, stored = t.storeRows, true
	}
	var skips [3]skipSet
	skip := skips[:0]
	for _, s := range beforeFirstRule {
		if s.filter {
			if f := t.filters[s.name]; f != nil {
				skip = append(skip, f(now))
			}
		} else if f := t.calls[s.name]; f != nil {
			f(now)
		}
		if s.step != "" {
			b.lag.mark(b.clock.Now(), s.step)
		}
	}
	var (
		name   string
		action botclient.Action
	)
	for i := range rows {
		r := &rows[i]
		if stored || !slices.ContainsFunc(skip, func(s skipSet) bool { return s.has(r.name) }) {
			if a, ok := r.run(now); ok {
				name, action = r.name, a
				b.lag.mark(b.clock.Now(), r.step)
				break
			}
		}
		if r.last {
			b.lag.mark(b.clock.Now(), r.step)
		}
	}
	for _, step := range wakeAfter {
		if f := t.afters[step]; f != nil {
			f(name, action, now)
		}
	}
	b.lag.mark(b.clock.Now(), stepAfter)
	return name, action
}
