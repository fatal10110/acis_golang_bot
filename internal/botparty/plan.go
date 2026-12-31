package botparty

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
)

// Why a party broke or a member was dropped (Party.Why; the supervisor logs it).
const (
	WhyBadCommand    = "bad command"
	WhyLeaderCleared = "leader cleared its slot"
	WhyLeaderOff     = "leader ineligible"
	WhyLeaderCalled  = "leader called back by its preset"
	WhyLeaderGone    = "leader gone"
	WhyLeaderLeft    = "leader left the pin"
	WhyNoMember      = "no bot member"
	WhyNoHealer      = "no healer"
	WhyNoSpot        = "no spot"
	WhySpread        = "level spread"
	WhyCutoff        = "xp cutoff"
	WhyDissolved     = "dissolved by the panel"
	WhyAutoOff       = "auto parties off"
	WhyTaken         = "a bot taken by the panel"
	WhyPlayerParty   = "leader in a player's party"
)

// Why a free healer is in no party after a pass (State.Unseated, #977; composition.md,
// "Grouping"; the supervisor logs each change).
const (
	WhySeatWaits    = "its group waits (FormPerPass)"
	WhySeatNextPass = "a party it fits takes one member a pass"
	WhySeatFull     = "every party it fits is full (MaxSize)"
	// WhySeatNone: no party of its town and band, and no healerless Damage candidate of its band
	// in another town (crossTown, #995).
	WhySeatNone = "no party of its town and band"
	// WhySeatNoTrip: no party of its town and band, and its adena pays the trip to and back from
	// no town with a healerless Damage candidate of its band (Candidate.PaidTowns, #995).
	WhySeatNoTrip = "no paid trip to a town with a healerless Damage candidate"
)

// Plan returns the organizer's next state and the orders that move the parties toward the groups
// policy wants, given its current state and every candidate bot, at now. It never mutates s.
//
// A pass forgets the parties the last one broke, tends every live party (timers, drops, breaks),
// fills short parties and forms new ones (composition.md, "Grouping"), orders every bot whose
// slot differs from its record (join first, lead once each join was answered nil), and sends
// unparty to every bot holding a slot no live record gives it.
func Plan(s State, cands []Candidate, p Policy, now time.Time) (State, []Order) {
	return PlanDemand(s, cands, nil, p, now)
}

// PlanDemand is Plan with the demand ledger's hunt orders this pass, highest worth first (DH5,
// docs/demand-hunts.md): it ends the demand parties whose order ended (tendHunt) and forms one
// for an order a party of free bots beats its earnings on (demand) before grouping the rest. With
// no orders and no demand party it plans as Plan.
func PlanDemand(s State, cands []Candidate, hunts []HuntOrder, p Policy, now time.Time) (State, []Order) {
	return PlanDrive(s, cands, hunts, nil, p, now)
}

// PlanDrive is PlanDemand with the recipes the drive may hunt this pass (drive.go, #1552): it ends
// the drive parties whose recipe is done and forms one for the first recipe a group of free
// new-brain bots finds scrolls for, within Policy.Drive. With no recipes and no drive party it plans
// as PlanDemand.
func PlanDrive(s State, cands []Candidate, hunts []HuntOrder, recipes []DriveRecipe, p Policy, now time.Time) (State, []Order) {
	pl := &planner{
		hunts:   hunts,
		recipes: recipes,
		p:       p,
		now:     now,
		st:      s.clone(),
		cands:   cands,
		by:      make(map[string]*Candidate, len(cands)),
		emitted: make(map[string]bool),
	}
	for i := range cands {
		pl.by[cands[i].Account] = &cands[i]
	}
	pl.expire()
	pl.pins()
	for i := range pl.st.Parties {
		pl.tend(&pl.st.Parties[i])
	}
	pl.demand(pl.free())
	pl.drive()
	pl.group()
	for i := range pl.st.Parties {
		if pl.st.Parties[i].State != Broken {
			pl.order(&pl.st.Parties[i])
		}
	}
	pl.sweep()
	return pl.st, pl.orders
}

// planner is one pass of Plan.
type planner struct {
	p     Policy
	now   time.Time
	st    State
	cands []Candidate
	// hunts are the demand ledger's hunt orders this pass (PlanDemand).
	hunts []HuntOrder
	// recipes are the recipes the drive may hunt this pass (PlanDrive).
	recipes []DriveRecipe
	by      map[string]*Candidate
	// changed are the parties whose members changed this pass: they are not filled.
	changed map[int]bool
	orders  []Order
	emitted map[string]bool
}

// expire forgets the parties the last pass broke, and cool-downs and bans that ran out.
func (pl *planner) expire() {
	pl.st.Unpin = nil
	pl.st.Parties = slices.DeleteFunc(pl.st.Parties, func(pt Party) bool { return pt.State == Broken })
	for a, t := range pl.st.Freed {
		if pl.now.Sub(t) >= pl.p.Cooldown {
			delete(pl.st.Freed, a)
		}
	}
	for k, until := range pl.st.PairBans {
		if !pl.now.Before(until) {
			delete(pl.st.PairBans, k)
		}
	}
	for a, until := range pl.st.DemandCool {
		if !pl.now.Before(until) {
			delete(pl.st.DemandCool, a)
		}
	}
	for npc, until := range pl.st.OrderCool {
		if !pl.now.Before(until) {
			delete(pl.st.OrderCool, npc)
		}
	}
	for k, until := range pl.st.DriveCool {
		if !pl.now.Before(until) {
			delete(pl.st.DriveCool, k)
		}
	}
	pl.changed = make(map[int]bool)
}

// sent is the run's Sent; a new run has none.
func sent(c *Candidate) Sent {
	if c.NewRun {
		return Sent{}
	}
	return c.Sent
}

// pending reports an order not answered yet: the slot then says nothing and the bot gets no
// further order.
func pending(c *Candidate) bool { return sent(c).Answer == AnswerPending }

// refused reports o as the order Command.valid refused last: never resent.
func refused(c *Candidate, o Order) bool {
	s := sent(c)
	return s.Answer == AnswerBadCommand && s.Order.Kind == o.Kind && slices.Equal(s.Order.Names, o.Names)
}

// delivered reports a run that holds pt's slot by an answered order of pt's: from then on an
// empty slot means the bot cleared it itself.
func delivered(c *Candidate, pt *Party) bool {
	s := sent(c)
	if !pt.Ordered[c.Account] || s.Answer != AnswerOK {
		return false
	}
	if c.Account == pt.Leader.Account {
		return s.Order.Kind == OrderLead
	}
	return s.Order.Kind == OrderJoin && len(s.Order.Names) > 0 && s.Order.Names[0] == pt.Leader.Character
}

// cleared reports a run that cleared pt's slot itself.
func cleared(c *Candidate, pt *Party) bool {
	return !pending(c) && c.Slot == "" && delivered(c, pt)
}

// partyBot reports c a bot that takes part in bot parties: one that plays in a party
// (Candidate.PlaysParty) and that its weight (Policy.Weights) puts above 0 (#1008). A pin keeps
// to it (leftPin, pins): the organizer's carry does not reach one.
func (pl *planner) partyBot(c *Candidate) bool { return c.PlaysParty && pl.p.Weights.Of(c) > 0 }

// carryBot reports c a bot the organizer groups whatever its weight: one that plays in a party
// and is stranded (#946) or carried in a party it joined so, which the weight of 0 of a `town`
// bot does not keep out (#1045, owner 2026-12-14). It leads none (group skips a stranded
// candidate). Once it is neither stranded nor carried, a weight of 0 puts it out of the party
// bots again.
func carryBot(c *Candidate) bool { return c.PlaysParty && (c.Stranded || c.Carried) }

// offOnPurpose reports a bot made ineligible on purpose: mode off, out of the party bots
// (partyBot) and not one the carry takes whatever its weight (carryBot), called back by its
// preset (PartyCall, #1008), a standing or whispered order.
func (pl *planner) offOnPurpose(c *Candidate) bool {
	return c.Mode == ModeOff || !pl.partyBot(c) && !carryBot(c) || c.PartyCall != "" || c.Order != "" || c.Whispered
}

// leftPin reports a pinned bot that leaves its pin: its delivered slot reads empty with PartyLeft
// left, or the panel set it off or out of the party bots (partyBot). A pin keeps a bot its preset
// calls back (PartyCall), as it keeps one band or composition would not group.
func (pl *planner) leftPin(c *Candidate, pt *Party) bool {
	return c.Mode == ModeOff || !pl.partyBot(c) || cleared(c, pt) && c.PartyLeft == LeftLeft
}

// seatsWorkshop reports a bot among pt's that joins only a party keeping its loot (KeepersOnly: a
// workshop, #1008): pt is formed with loot rule 0.
func (pl *planner) seatsWorkshop(pt *Party) bool {
	for _, a := range pt.accounts() {
		if c := pl.by[a]; c != nil && c.KeepersOnly {
			return true
		}
	}
	return false
}

// online is the candidate of account online in the world, nil for none.
func (pl *planner) online(account string) *Candidate {
	if c := pl.by[account]; c != nil && c.Online {
		return c
	}
	return nil
}

// live are the accounts of the parties not broken.
func (pl *planner) live() map[string]bool {
	out := make(map[string]bool)
	for i := range pl.st.Parties {
		if pl.st.Parties[i].State != Broken {
			for _, a := range pl.st.Parties[i].accounts() {
				out[a] = true
			}
		}
	}
	return out
}

// cooling reports a bot freed less than Cooldown ago.
func (pl *planner) cooling(account string) bool {
	t, ok := pl.st.Freed[account]
	return ok && pl.now.Sub(t) < pl.p.Cooldown
}

// since reports a timer set at least d ago.
func (pl *planner) since(t time.Time, d time.Duration) bool {
	return !t.IsZero() && pl.now.Sub(t) >= d
}

// setTimer sets *t to now the first pass cond holds and clears it while it fails.
func (pl *planner) setTimer(t *time.Time, cond bool) {
	switch {
	case !cond:
		*t = time.Time{}
	case t.IsZero():
		*t = pl.now
	}
}

// holdNoSpot holds pt's NoSpotSince while trip, its leader with no spot on its carry trip
// (Candidate.CarryTrip, #1045): the trip takes the party to a spot of its band, so the time it
// stands does not count toward NoSpotFor and the party does not break on no spot meanwhile. Once
// it ends with the leader still holding no spot, NoSpotSince moves on by the time it stood. A
// carry the leader takes no trip for (no fare paid, none its adena pays) runs NoSpotFor as any
// other party.
func (pl *planner) holdNoSpot(pt *Party, trip bool) {
	switch {
	case trip && pt.CarryTripSince.IsZero():
		pt.CarryTripSince = pl.now
	case !trip && !pt.CarryTripSince.IsZero():
		if !pt.NoSpotSince.IsZero() {
			pt.NoSpotSince = pt.NoSpotSince.Add(pl.now.Sub(pt.CarryTripSince))
		}
		pt.CarryTripSince = time.Time{}
	}
}

// setMapTimer is setTimer for one account's timer of m.
func (pl *planner) setMapTimer(m map[string]time.Time, account string, cond bool) {
	t := m[account]
	pl.setTimer(&t, cond)
	if t.IsZero() {
		delete(m, account)
		return
	}
	m[account] = t
}

// tend runs the timers, drops and breaks of a live party.
func (pl *planner) tend(pt *Party) {
	if pt.GoneSince == nil {
		pt.GoneSince = make(map[string]time.Time)
	}
	if pt.BehindSince == nil {
		pt.BehindSince = make(map[string]time.Time)
	}
	if pt.Ordered == nil {
		pt.Ordered = make(map[string]bool)
	}
	leader := pl.by[pt.Leader.Account]
	lOnline := pl.online(pt.Leader.Account)
	if why := pl.badCommand(pt); why != "" {
		pl.breakParty(pt, why)
		return
	}
	switch {
	case pt.Dissolve != "":
		pl.breakParty(pt, pt.Dissolve)
		return
	case pl.st.AutoOff && !pt.Pinned:
		pl.breakParty(pt, WhyAutoOff)
		return
	case leader != nil && pl.strayed(pt, leader):
		pl.breakParty(pt, WhyPlayerParty)
		return
	}
	rng := int64(pl.p.Range) * int64(pl.p.Range)
	kept := pt.Members[:0]
	for _, m := range pt.Members {
		c := pl.by[m.Account]
		mOnline := c != nil && c.Online
		pl.setMapTimer(pt.GoneSince, m.Account, !mOnline)
		// An offline snapshot keeps a stale position: only both online count.
		pl.setMapTimer(pt.BehindSince, m.Account,
			mOnline && lOnline != nil && dist2(c.Position, lOnline.Position) > rng)
		isHealer := c != nil && c.healer()
		if isHealer {
			pt.healerSeen = m.Account
		}
		if cause := pl.dropped(pt, m, c); cause != "" {
			pt.lost = pl.absent(m.Account, c, lOnline, cause)
			if isHealer || m.Account == pt.healerSeen {
				pt.lostHealer = pt.lost
			}
			delete(pt.GoneSince, m.Account)
			delete(pt.BehindSince, m.Account)
			delete(pt.Ordered, m.Account)
			pl.st.Freed[m.Account] = pl.now
			pl.changed[pt.ID] = true
			continue
		}
		kept = append(kept, m)
	}
	pt.Members = kept

	names := pt.memberNames()
	memberOnline, healer := false, false
	for _, m := range pt.Members {
		if c := pl.online(m.Account); c != nil {
			memberOnline = true
			healer = healer || c.HP > 0 && c.healer()
		}
	}
	leads := lOnline != nil && lOnline.Leader == lOnline.Character &&
		slices.ContainsFunc(lOnline.Members, func(n string) bool { return slices.Contains(names, n) })
	led := leader != nil && delivered(leader, pt)
	pl.setTimer(&pt.LeaderGoneSince, lOnline == nil || led && memberOnline && !leads)
	// A demand party's leader stands off its hunt's spot as one with no spot (DH5).
	noSpot := lOnline != nil && (lOnline.Spot == "" || pt.Hunt != nil && lOnline.Spot != pt.Hunt.Spot)
	pl.setTimer(&pt.NoSpotSince, noSpot)
	pl.holdNoSpot(pt, noSpot && lOnline.CarryTrip)
	pl.setTimer(&pt.NoHealerSince, !healer)
	if leads && pt.State == Forming {
		pt.State, pt.Since = Active, pl.now
	}

	if pt.Pinned {
		switch {
		case leader != nil && pl.leftPin(leader, pt):
			pl.breakParty(pt, WhyLeaderLeft)
		case len(pt.Members) == 0:
			pt.Missing = pt.lost
			pl.breakParty(pt, WhyNoMember)
		}
		return
	}
	switch {
	case leader != nil && cleared(leader, pt):
		pl.breakParty(pt, WhyLeaderCleared)
	case leader != nil && leader.PartyCall != "":
		pl.breakParty(pt, WhyLeaderCalled)
	case leader != nil && (pl.offOnPurpose(leader) || leader.Role() != RoleDamage):
		pl.breakParty(pt, WhyLeaderOff)
	case pl.since(pt.LeaderGoneSince, pl.p.LeaderGone):
		pl.breakParty(pt, WhyLeaderGone)
	case pl.huntFound(pt):
		// Before the members' leaving: the finder's sale trip takes the party's members off it, and the
		// party ended on the find, not on their going.
		pl.breakParty(pt, WhyDemandFound)
	case len(pt.Members) == 0:
		pt.Missing = pt.lost
		pl.breakParty(pt, WhyNoMember)
	case pl.since(pt.NoHealerSince, pl.p.NoHealerFor):
		pt.Missing = pl.missingHealer(pt, lOnline)
		pl.breakParty(pt, WhyNoHealer)
	case pt.CarryTripSince.IsZero() && pl.since(pt.NoSpotSince, pl.p.NoSpotFor):
		for _, m := range pt.Members {
			pl.st.PairBans[pairKey(pt.Leader.Account, m.Account)] = pl.now.Add(pl.p.RePairAfter)
		}
		switch {
		case pt.Drive:
			// Its source's spot out of the leader's claim (the fight model, the reach): the next best
			// source is tried, this one again after the cooldown.
			pl.st.DriveCool[DriveKey{pt.Hunt.Items[0], pt.Hunt.NPC}] = pl.now.Add(pl.p.Demand.Cooldown)
		case pt.Hunt != nil:
			// Its order's spot out of the leader's claim: the next free bots form it not again at once.
			pl.st.OrderCool[pt.Hunt.NPC] = pl.now.Add(pl.p.Demand.Cooldown)
		}
		pl.breakParty(pt, WhyNoSpot)
	case pl.spread(pt) > pl.p.MaxSpread:
		pl.breakParty(pt, WhySpread)
	case !pl.p.XPCutoff.Counts(pl.levels(pt)):
		// A bot member the server's cutoff leaves out earns nothing there (#1007).
		pl.breakParty(pt, WhyCutoff)
	case pt.Drive:
		pl.tendDrive(pt)
	case pt.Hunt != nil:
		pl.tendHunt(pt)
	}
}

// badCommand is WhyBadCommand when Command.valid refused an order of pt's.
func (pl *planner) badCommand(pt *Party) string {
	for _, a := range pt.accounts() {
		if c := pl.by[a]; c != nil && pt.Ordered[a] && sent(c).Answer == AnswerBadCommand {
			return WhyBadCommand
		}
	}
	return ""
}

// dropped is why pt drops a member this pass (Absent*), "" while it keeps it. An auto party
// drops a member that cleared its slot, was gone past LeaderGone, fell behind past BehindFor
// (the pair banned) or was made ineligible on purpose; a pin only one that left it. Either drops
// an awaiting bot that strayed into a player's party.
func (pl *planner) dropped(pt *Party, m Member, c *Candidate) string {
	if c != nil && pl.strayed(pt, c) {
		delete(pt.Await, m.Account)
		if pt.Pinned {
			pl.st.Unpin = append(pl.st.Unpin, m.Account)
		}
		return AbsentStrayed
	}
	if pt.Pinned {
		if c != nil && pl.leftPin(c, pt) {
			pl.st.Unpin = append(pl.st.Unpin, m.Account)
			return AbsentLeftPin
		}
		return ""
	}
	switch {
	case c != nil && cleared(c, pt):
		return cmp.Or(c.PartyLeft, AbsentCleared)
	case c != nil && pl.offOnPurpose(c):
		return AbsentIneligible
	case pl.since(pt.GoneSince[m.Account], pl.p.LeaderGone):
		return AbsentGone
	case pl.since(pt.BehindSince[m.Account], pl.p.BehindFor):
		pl.st.PairBans[pairKey(pt.Leader.Account, m.Account)] = pl.now.Add(pl.p.RePairAfter)
		return AbsentBehind
	}
	return ""
}

// absent is account as its party lacks it from this pass on for cause: what its candidate c,
// nil for no live run, was doing, and how far it stood from its online leader.
func (pl *planner) absent(account string, c, leader *Candidate, cause string) Absent {
	a := Absent{Account: account, Cause: cause, Distance: -1, At: pl.now}
	if c == nil {
		return a
	}
	a.Dead, a.Rule, a.Errand = c.HP <= 0, c.Rule, c.Errand
	if c.Online && leader != nil {
		a.Distance = int64(math.Sqrt(float64(dist2(c.Position, leader.Position))))
	}
	return a
}

// healerMember reports a healer in pt's member of account: what its candidate c is, and with no
// live run (c nil) what pt last saw of it.
func (pt *Party) healerMember(account string, c *Candidate) bool {
	if c == nil {
		return account == pt.healerSeen
	}
	return c.healer()
}

// missingHealer is the healer a party broken for want of one lacks: a healer member, dead or
// offline (no live run included), else the latest healer it dropped, else its latest member dropped.
func (pl *planner) missingHealer(pt *Party, leader *Candidate) Absent {
	for _, m := range pt.Members {
		c := pl.by[m.Account]
		if !pt.healerMember(m.Account, c) {
			continue
		}
		cause := AbsentDead
		if c == nil || !c.Online {
			cause = AbsentOffline
		}
		return pl.absent(m.Account, c, leader, cause)
	}
	if pt.lostHealer.Account != "" {
		return pt.lostHealer
	}
	return pt.lost
}

// spread is the level spread of the party's bot members with a live run.
func (pl *planner) spread(pt *Party) int32 {
	ls := pl.levels(pt)
	if len(ls) == 0 {
		return 0
	}
	return slices.Max(ls) - slices.Min(ls)
}

// levels are the levels of pt's bot members with a candidate this pass.
func (pl *planner) levels(pt *Party) []int32 {
	var ls []int32
	for _, a := range pt.accounts() {
		if c := pl.by[a]; c != nil {
			ls = append(ls, c.Level)
		}
	}
	return ls
}

// breakParty breaks pt: every member is freed, a pin's rows are cleared, and the sweep sends
// unparty, the leader first. A leader the panel took into another party is left to that one.
func (pl *planner) breakParty(pt *Party, why string) {
	pt.State, pt.Why, pt.Since = Broken, why, pl.now
	for _, a := range pt.accounts() {
		if pl.inOther(pt, a) {
			continue
		}
		pl.st.Freed[a] = pl.now
		if pt.Pinned {
			pl.st.Unpin = append(pl.st.Unpin, a)
		}
	}
}

// inOther reports account a in a live party other than pt.
func (pl *planner) inOther(pt *Party, a string) bool {
	for i := range pl.st.Parties {
		if o := &pl.st.Parties[i]; o.ID != pt.ID && o.State != Broken && slices.Contains(o.accounts(), a) {
			return true
		}
	}
	return false
}

// memberNames are the character names of pt's members but the leader.
func (pt *Party) memberNames() []string {
	out := make([]string, 0, len(pt.Members))
	for _, m := range pt.Members {
		out = append(out, m.Character)
	}
	return out
}

// joinOrder is the join slot of member m of pt: the leader, then the other members.
func (pt *Party) joinOrder(m Member) Order {
	names := []string{pt.Leader.Character}
	for _, o := range pt.Members {
		if o.Account != m.Account {
			names = append(names, o.Character)
		}
	}
	return Order{Account: m.Account, Kind: OrderJoin, Names: names}
}

// order orders every bot of a live party whose slot differs from its record. Members get join
// first; the leader gets lead once each member with a live run holds its join, or at once when
// the lead only drops names (organizer.md, "Formation order"). While a pin's leader is offline
// its members get no join.
func (pl *planner) order(pt *Party) {
	lOnline := pl.online(pt.Leader.Account) != nil
	ready := true
	for _, m := range pt.Members {
		c := pl.by[m.Account]
		if c == nil {
			continue
		}
		if pl.awaiting(pt, c) {
			ready = false
			continue
		}
		o := pt.joinOrder(m)
		o.NonHitter = pt.nonHitter(m.Character)
		if pending(c) || c.Slot != o.Slot() {
			ready = false
		}
		if pending(c) || pt.Pinned && (!lOnline || c.Whispered) {
			continue
		}
		if c.Slot != o.Slot() {
			pl.emit(pt, c, o)
		}
	}
	leader := pl.by[pt.Leader.Account]
	if leader == nil || pl.awaiting(pt, leader) || pending(leader) || pt.Pinned && leader.Whispered {
		return
	}
	if !pt.Ordered[leader.Account] {
		// The rule of the party's first invitation is the server's for good: set before the lead
		// is first ordered (#1008).
		pt.Keepers = pt.Keepers || pl.seatsWorkshop(pt)
	}
	o := Order{Account: leader.Account, Kind: OrderLead, Names: pt.memberNames(), Keepers: pt.Keepers, NonHitter: pt.nonHitter(pt.Leader.Character), Hunt: pt.Hunt}
	if leader.Slot == o.Slot() {
		return
	}
	if ready || subset(o.Names, slotNames(leader.Slot, OrderLead)) {
		pl.emit(pt, leader, o)
	}
}

// awaiting reports a bot of pt.Await that is not ready for pt's slot yet, and hands it unparty
// while it holds a slot with no order pending. It leaves Await once online with no slot, no
// order pending and no party.
func (pl *planner) awaiting(pt *Party, c *Candidate) bool {
	if !pt.Await[c.Account] {
		return false
	}
	switch {
	case pending(c):
	case c.Slot != "":
		pl.emit(nil, c, Order{Account: c.Account, Kind: OrderUnparty})
	case c.Online && c.Leader == "":
		delete(pt.Await, c.Account)
		return false
	}
	return true
}

// strayed reports a bot of pt.Await online with no slot and no order pending in a party no bot
// candidate leads: a player's party, which no unparty takes it out of, so it would await forever.
func (pl *planner) strayed(pt *Party, c *Candidate) bool {
	if !pt.Await[c.Account] || !c.Online || c.Slot != "" || pending(c) || c.Leader == "" {
		return false
	}
	return !slices.ContainsFunc(pl.cands, func(o Candidate) bool { return o.Character == c.Leader })
}

// slotNames are the names of a slot of kind k, nil for another slot.
func slotNames(slot string, k OrderKind) []string {
	rest, ok := strings.CutPrefix(slot, k.String()+" ")
	if !ok {
		return nil
	}
	return strings.Split(rest, " ")
}

// subset reports every name of a in b.
func subset(a, b []string) bool {
	for _, n := range a {
		if !slices.Contains(b, n) {
			return false
		}
	}
	return true
}

// emit hands o to c, unless o is what Command.valid refused last; pt, when set, records it.
func (pl *planner) emit(pt *Party, c *Candidate, o Order) {
	if refused(c, o) || pl.emitted[c.Account] {
		return
	}
	if pt != nil {
		pt.Ordered[c.Account] = true
	}
	pl.emitted[c.Account] = true
	pl.orders = append(pl.orders, o)
}

// sweep sends unparty to every bot holding a slot that no live record gives it and no order
// pending: the broken parties' first, each leader first, then the rest in candidate order.
func (pl *planner) sweep() {
	live := pl.live()
	unparty := func(a string) {
		c := pl.by[a]
		if c == nil || live[a] || c.Slot == "" || pending(c) {
			return
		}
		pl.emit(nil, c, Order{Account: a, Kind: OrderUnparty})
	}
	for i := range pl.st.Parties {
		if pl.st.Parties[i].State == Broken {
			for _, a := range pl.st.Parties[i].accounts() {
				unparty(a)
			}
		}
	}
	for i := range pl.cands {
		unparty(pl.cands[i].Account)
	}
}
