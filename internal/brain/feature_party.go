package brain

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/buffs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/death"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/farming"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partybuffer"
	"github.com/fatal10110/acis_golang_bot/internal/brain/prompts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/rest"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/townhops"
	"github.com/fatal10110/acis_golang_bot/internal/brain/training"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// The party's entry (docs/new-brain.md sections 1, 4 and 5; docs/new-brain/party.md,
// party-follow.md, party-spots.md): the rows "raise", "party",
// "channel", "assist", "leader" (death's body), "pull" and "follow" of the play
// table; the handlers on both sides of World.Apply (the captures "holdParty",
// before it, and "partyEnd", after it, read the membership the kernel's record
// holds); the calls before the first rule and the filter "playerTown"; the send
// hooks of the leave, the answer, the run toggle and the raise; and the wake
// sources of the follow's re-path, the defend plan and the strand's settle.
//
// The rows "fare" (a giver's debt) and "craftgive" (a member's hand-over of the crafting items it owes
// its keeper), their handlers before the world applies the trade's end and the refusal of a request, the
// purse and keeper calls before the first rule, and the keep of the crafting items aside (the tag
// "fares"; docs/new-brain/party-fares.md). The workshop, the arena trip, the hunt and the store that the
// party's hooks name: each is nil, its off answer, until its feature sets it
// (peek[*party.Party](b, "party").Hooks()); so are the trade's hooks of the fares (feature_trade.go).
//
// It sets, on the packages below it: orders' ClearSlot, SetSlot, Unparty,
// HeardJoin, InviteMe and DropPlans (chained after partybuffer's); death's Crew,
// PartyTrip, ChaseRecall, RecallAfterLeader, LeaderReported, ClearJoin and
// MemberWalk;
// status' Stranded, Carried, CarryTrip and PartyCall; spots' Crew, ClaimHunt,
// PartyExpRates, MemberDie, LogNoCarryTrip and Left (chained after farming's);
// trip's GatherHold, Regrouping, CannotFollow and FareHold; loot's keeper hooks (KeeperTakes, KeptForKeeper,
// KeepForKeeper, KeeperFits, RequeueKept); warehouse's CraftAside (also a keep of the needs list); farming's
// Gathering; combat's DefendTarget; buffs' PartyTrip; partybuffer's PartyTrip and
// TownOf; training's Held; the prompts' strand test; and every errand visitor's
// party answers (SetParty).

func init() {
	register(featureEntry{place: "party", feature: botclient.FeatureParty, tags: []string{"party", "fares"}, wire: wireParty})
}

// visitor builds the NPC approach of an errand feature and keeps it, so that the
// party sets its answers on it (SetParty): the party's own wire sets them on the
// visitors of the entries wired before it, and this sets them on one built by an
// entry wired after it (a place after "party" in the layer order), whose party is
// wired already. The Newbie Guide's has none (it is picked by its own loop) and
// is built directly.
func (b *Brain) visitor(c errand.Config) *errand.Visitor {
	v := errand.NewVisitor(c)
	b.visitors = append(b.visitors, v)
	if pt, ok := b.parts.values["party"].(*party.Party); ok && b.parts.wired["party"] {
		v.SetParty(pt)
	}
	return v
}

func wireParty(b *Brain) {
	pt := valueOf(b, "party", func() *party.Party { return newParty(b) })
	wireDown(b, pt)

	b.supplyRule(botclient.FeatureParty, "raise", rule{run: pt.Raise})
	b.supplyRule(botclient.FeatureParty, "party", rule{run: pt.Rule})
	b.supplyRule(botclient.FeatureParty, "channel", rule{run: pt.ChannelRule})
	b.supplyRule(botclient.FeatureParty, "assist", rule{run: pt.Assist})
	b.supplyRule(botclient.FeatureParty, "fare", rule{run: pt.FareRule})
	b.supplyRule(botclient.FeatureParty, "craftgive", rule{run: pt.CraftGiveRule})
	b.supplyRule(botclient.FeatureParty, "leader", rule{run: peek[*death.Death](b, "death").Leader})
	b.supplyRule(botclient.FeatureParty, "pull", rule{run: pt.Pull})
	b.supplyRule(botclient.FeatureParty, "follow", rule{run: pt.Follow})

	// Before the world applies an event: the party's membership as it stood, which
	// "spotJoin" and "partyEnd" read after it; the lead's own events (a dispersal
	// counts the members it drops); the leader's jump read from where it stood.
	b.handleEvery("holdParty", func(botclient.Event, time.Time) {
		in := b.world.Party.In()
		b.rec.InParty, b.rec.Member = in, in && b.world.Party.LeaderID != b.world.Self.ObjectID
	})
	b.handle("partyLead", func(ev any, now time.Time) { pt.LeadEvent(ev.(botclient.Event), now) },
		botclient.SystemMessage{}, botclient.JoinParty{}, botclient.PartySmallWindowDelete{}, botclient.PartySmallWindowDeleteAll{})
	handleKind(b, "partyTrip", func(e botclient.TeleportToLocation, now time.Time) { pt.PartyTripEvent(e, now) })

	// A giver's trade ends, or its request is refused, before the world clears the trade it counts.
	b.handle("fare", func(ev any, _ time.Time) { pt.FareEvent(ev.(botclient.Event)) },
		botclient.SendTradeDone{}, botclient.SystemMessage{})
	b.handle("craftGive", func(ev any, now time.Time) { pt.CraftGiveEvent(ev.(botclient.Event), now) },
		botclient.SendTradeDone{}, botclient.SystemMessage{})

	// After it: the slot, the spot given back on a join, the party's end, the
	// raise's refusal and the hits that start the member's defence.
	b.handle("slotParty", func(ev any, now time.Time) { pt.SlotEvent(ev.(botclient.Event), now) },
		botclient.PartySmallWindowAll{}, botclient.PartySmallWindowAdd{},
		botclient.PartySmallWindowDelete{}, botclient.PartySmallWindowDeleteAll{})
	handleKind(b, "spotJoin", func(e botclient.PartySmallWindowAll, _ time.Time) { pt.SpotJoin(e, b.rec.InParty) })
	b.handleEvery("partyEnd", func(_ botclient.Event, now time.Time) { pt.PartyEnd(b.rec.InParty, b.rec.Member, now) })
	handleKind(b, "raiseProposed", func(e botclient.SystemMessage, now time.Time) { pt.RaiseProposed(e.ID, now) })
	b.handle("mateHit", func(ev any, now time.Time) {
		switch e := ev.(type) {
		case botclient.Attack:
			for _, h := range e.Hits {
				pt.MateHit(e.AttackerID, h.TargetID, now)
				pt.FoughtHit(e.AttackerID, h.TargetID, 0, now)
			}
		case botclient.MagicSkillUse:
			pt.MateHit(e.CasterID, e.TargetID, now)
			pt.FoughtHit(e.CasterID, e.TargetID, e.SkillID, now)
		}
	}, botclient.Attack{}, botclient.MagicSkillUse{})

	// Before the first rule of a decision, in the order of beforeFirstRule: the
	// join trip ends before the trip to the leader goes; a member of a player's
	// party in a town its leader left drops its town errands and the errands marked
	// stays wait (the filter always runs, whatever the buffer's one says).
	b.supplyCall("endJoinTrip", pt.EndJoinTrip)
	b.supplyCall("partyStrandTick", pt.StrandTick)
	b.supplyCall("carryTick", pt.CarryTick)
	b.supplyCall("purseTick", func(time.Time) { pt.PurseTick() })
	b.supplyCall("keeperTick", pt.KeeperTick)
	b.supplyCall("headBackTick", pt.HeadBackTick)
	b.supplyFilter("playerTown", func(now time.Time) skipSet {
		if pt.TownTick(now) {
			return staysRows
		}
		holding := pt.BelowHold(now)
		if len(holding) == 0 {
			return nil
		}
		return slices.DeleteFunc(slices.Clone(belowRows), func(r string) bool { return slices.Contains(holding, r) })
	})
	b.supplyCall("tripToBotLeader", pt.TripToBotLeader)

	// After a frame went out. A withdrawal resets the leader watch, an answer to an
	// invitation makes the next window the answer's (the orders' own hook clears the
	// withdrawal), the run toggle settles, and a raise is recorded after combat's own
	// cast and item records.
	b.supplySent("leavePartySent", []botclient.ActionKind{botclient.ActLeaveParty, botclient.ActAnswerParty},
		func(a botclient.Action, _ time.Time) {
			if a.Kind() == botclient.ActLeaveParty {
				pt.LeavePartySent()
				return
			}
			pt.AnswerSent(a)
		})
	b.supplySent("runToggleSent", []botclient.ActionKind{botclient.ActWalkRun}, pt.FollowSent)
	b.supplySent("raiseSent", []botclient.ActionKind{botclient.ActCast, botclient.ActUseItem}, func(a botclient.Action, now time.Time) {
		pt.RaiseSent(a, now)
		pt.RecallSent(a, now)
	})

	// The scrolls it raises with are a want of the supplies tier, a rider; the crafting items it keeps aside
	// for a later hand-over are kept from every sale and drop.
	b.needsAdd("party", needs.Provider{Wants: pt.Wants, Keeps: pt.CraftAside})

	b.wakes = append(b.wakes,
		wakeSource{name: "follow", due: pt.FollowDue, spend: pt.FollowSpend},
		wakeSource{name: "defend", due: pt.DefendDue, spend: pt.DefendSpend},
		wakeSource{name: "strand", due: pt.StrandDue, spend: pt.StrandSpend})
}

// newParty is the party of the brain, over the features below it.
func newParty(b *Brain) *party.Party {
	return party.New(party.Deps{
		World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
		Orders: peek[*orders.Orders](b, "orders"), Spots: peek[*spots.Spots](b, "spots"),
		Death: peek[*death.Death](b, "death"), Trip: peek[*trip.Trip](b, "trip"),
		Pvp: peek[*pvp.Pvp](b, "pvp"), TownHops: peek[*townhops.TownHops](b, "townhops"),
		Allow: func(a botclient.Action, now time.Time) bool { return b.pace.Allow(a.Gate(), now) },
		React: func(now time.Time) { b.wakeBy(now.Add(b.reactDelay())) },
		FollowDeps: party.FollowDeps{
			Walker: b.walker(), Combat: peek[*combat.Combat](b, "combat"), Rest: peek[*rest.Rest](b, "rest"),
			PartyBuffer: peek[*partybuffer.PartyBuffer](b, "partybuffer"), Stand: b.sitStand(), Rand: b.rng, Log: b.log,
			Decision: func() string { return b.rules.decision.Rule },
			Build:    func() facts.Build { return b.built },
			Errand:   b.errandFact, Errands: func() []errand.Errand { return b.errands },
			Training: peek[*training.Training](b, "training"), SupplyTrip: peek[*supplytrip.SupplyTrip](b, "supplytrip"),
			Gear: peek[*gear.Gear](b, "gear"), StoodAt: b.stoodAt, Escape: b.walker().Escape(),
		},
		FareDeps: party.FareDeps{
			Recorder: errand.NewRecorder(b.world, b.log, b.metrics), Loot: peek[*loot.Loot](b, "loot"),
			Meter: peek[*usemeter.Meter](b, "usemeter"),
		},
	})
}

// wireDown sets what the packages below the party read of it, each on the hook of
// the package that reads it; a package that is off has no hooks to set.
func wireDown(b *Brain, pt *party.Party) {
	if h := peek[*orders.Orders](b, "orders").Hooks(); h != nil {
		h.ClearSlot, h.SetSlot, h.Unparty = pt.ClearSlot, pt.SetSlot, pt.Unparty
		h.HeardJoin, h.InviteMe = pt.HeardJoin, pt.InviteMe
		prev := h.DropPlans
		h.DropPlans = func() {
			if prev != nil {
				prev()
			}
			pt.DropPlans()
		}
	}
	if h := peek[*death.Death](b, "death").Hooks(); h != nil {
		h.Crew, h.PartyTrip, h.ClearJoin = pt.Crew, pt.PartyTrip, pt.ClearJoin
		h.ChaseRecall, h.RecallAfterLeader, h.LeaderReported = pt.ChaseRecall, pt.RecallAfterLeader, pt.LeaderReported
		h.MemberWalk, h.FollowsHome = pt.MemberDeath, pt.FollowsHome
	}
	if h := peek[*status.Status](b, "status").Hooks(); h != nil {
		h.Stranded, h.Carried, h.CarryTrip, h.PartyCall = pt.Stranded, pt.Carried, pt.CarryTrip, pt.Call
	}
	if h := peek[*spots.Spots](b, "spots").Hooks(); h != nil {
		h.Crew, h.ClaimHunt, h.PartyExpRates, h.MemberDie, h.LogNoCarryTrip = pt.Crew, pt.ClaimHunt, pt.PartyExpRates, pt.MemberDie, pt.LogNoCarryTrip
		prev := h.Left
		h.Left = func() {
			if prev != nil {
				prev()
			}
			pt.Left()
		}
	}
	if h := peek[*trip.Trip](b, "trip").Hooks(); h != nil {
		h.GatherHold, h.Regrouping, h.CannotFollow, h.FareHold = pt.GatherHold, pt.Regrouping, pt.CannotFollow, pt.FareHold
	}
	if h := peek[*loot.Loot](b, "loot").Hooks(); h != nil {
		h.KeeperTakes, h.KeptForKeeper, h.KeepForKeeper, h.KeeperFits, h.RequeueKept =
			pt.KeeperTakes, pt.KeptForKeeper, pt.KeepForKeeper, pt.KeeperFits, pt.RequeueKept
	}
	if h := peek[*warehouse.Warehouse](b, "warehouse").Hooks(); h != nil {
		h.CraftAside = pt.CraftAside
	}
	if h := peek[*farming.Farming](b, "farming").Hooks(); h != nil {
		h.Gathering = pt.Gathering
	}
	if h := peek[*combat.Combat](b, "combat").Hooks(); h != nil {
		h.DefendTarget = pt.DefendTarget
	}
	if h := peek[*buffs.Buffs](b, "buffs").Hooks(); h != nil {
		h.PartyTrip = pt.PartyTrip
	}
	if h := peek[*partybuffer.PartyBuffer](b, "partybuffer").Hooks(); h != nil {
		h.PartyTrip, h.TownOf = pt.PartyTrip, pt.TownOf
	}
	if h := peek[*training.Training](b, "training").Hooks(); h != nil {
		sp := peek[*spots.Spots](b, "spots")
		// A leader whose party carries a stranded member and that farms no spot yet,
		// and a member its party carries, hold no trainer errand (trainHeld).
		h.Held = func() bool {
			if view.Leading(b.world) {
				f := sp.Farm()
				return view.Carrying(b.world, &b.cfg) && !(f.Held || f.Beside)
			}
			return b.world.Party.In() && pt.Carried()
		}
	}
	peek[*prompts.Prompts](b, "prompts").SetStrandLeft(pt.StrandLeft)
	pt.Hooks().BotsBehind = pt.BotsBehind
	for _, v := range b.visitors {
		v.SetParty(pt)
	}
}
