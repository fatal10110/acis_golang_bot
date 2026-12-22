// Package inspect holds the panel's inspect of the new brain (docs/new-brain.md
// section 1, layer 1; #1157), the port of botclient's inspect.go: a one-off
// request in the bot's mailbox that the brain answers with what its world
// model holds of the inventory, the worn gear, the penalties and the effects,
// and, from the features above, the valuables ledger, a workshop's market
// state, the open recipe project and the worn shadow weapon's rental
// (docs/plan.md, the panel's inspect, #437).
//
// The brain asks the server for the inventory once (RequestItemList, of no
// rule) and answers once the ItemList that follows is applied, or with the
// model as it stands, marked stale, at the request's deadline: the server
// leaves the request unanswered while a shop or warehouse window is open
// (network/client_ingame.go handleRequestItemList, inventoryDisabled, 1500 ms
// after a window opens).
//
// The sender's limit: RequestItemList has no server gate (gateNone), so the
// frame bucket the kernel's send applies (FrameRate a second, a burst of ten)
// bounds it; one request goes out for all the inspects waiting, and the panel
// bounds the inspects themselves (one per bot in flight, a cooldown, a global
// cap). While a logout, a landing or a shop or market visit holds it, the
// request waits, retried at the frame rate until the deadline.
//
// The brain's goroutine owns an Inspect and calls every method; the package
// starts no goroutine. Every exported method is safe on a nil receiver and
// answers as an inspect that is off.
package inspect

import (
	"cmp"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

// Hooks are the facts of the features above, which each of them sets for its
// own field when the kernel wires it. nil is that feature off, and each
// field says what the Inspection holds then. The slices and values a hook
// returns (Valuables, Workshop, Project) are handed to the panel's goroutine,
// so a hook returns new ones it does not keep: answer clones only from the
// second reply on.
type Hooks struct {
	// Shop and Market say a shop or market visit is under way (shop, market).
	// The server answers a purchase with an ItemList too, and the visit takes
	// the next ItemList as its purchase's answer, so an inspect's request
	// waits for the visit to end. Off: false.
	Shop, Market func() bool
	// Valuables are the entries of the merchant's valuables ledger by
	// template and enchant, none while its policy is off (valuables). Off:
	// none.
	Valuables func() []botclient.HeldValuable
	// Workshop is the market state of a bot that plays the workshop, false
	// for one that does not (workshop, with the store, the warehouse and the
	// spots' hunt wants it reads). Off: nil.
	Workshop func(now time.Time) (botclient.WorkshopInspection, bool)
	// Project is any bot's open recipe project, false for none (project).
	// Off: nil.
	Project func() (botclient.ProjectInspection, bool)
	// Shadow is the worn shadow weapon's rental, false for none (multisell).
	// Off: nil.
	Shadow func(now time.Time) (botclient.ShadowInspection, bool)
}

// Deps is what New takes.
type Deps struct {
	World *botclient.World
	// Send is the kernel's send: it writes the frame if the pacer lets it go
	// out and reports whether it did. The frame it writes is of no rule, as
	// the inspect's wake is no decision.
	Send func(a botclient.Action, now time.Time) (bool, error)
	// Appearing reports that a loading-screen teleport's Appearing has not
	// gone out yet (the kernel's), and Logout is the kernel's logout. Both are
	// read only.
	Appearing func() bool
	Logout    *facts.Logout
	Hooks     Hooks
}

// Inspect is the panel's inspect of one bot's session.
type Inspect struct {
	w         *botclient.World
	send      func(a botclient.Action, now time.Time) (bool, error)
	appearing func() bool
	logout    *facts.Logout
	hooks     Hooks

	// state are the inspects not answered yet. They share one
	// RequestItemList: asked is set once it went out, wakeAt is when the next
	// try to send it is due, and deadline is the earliest of theirs.
	state botclient.InspectState
}

// New is the inspect of the bot in d.World.
func New(d Deps) *Inspect {
	return &Inspect{w: d.World, send: d.Send, appearing: d.Appearing, logout: d.Logout, hooks: d.Hooks}
}

// Hooks are the facts the features above set. Off: nil.
func (i *Inspect) Hooks() *Hooks {
	if i == nil {
		return nil
	}
	return &i.hooks
}

// Asked takes the inspect of m at now. One whose deadline passed (it waited in
// the mailbox between sessions) is answered at once and sends nothing; the
// others wait for the loop's next wake, which sends the one RequestItemList
// they share. Off: the reply is closed, as the panel gets when the brain
// carries out no inspect.
func (i *Inspect) Asked(m botclient.Mail, now time.Time) {
	reply := m.Inspect()
	if reply == nil {
		return
	}
	if i == nil {
		close(reply)
		return
	}
	if !now.Before(m.Deadline()) {
		reply <- i.inspection(now, true)
		return
	}
	s := &i.state
	if len(s.Replies()) == 0 || m.Deadline().Before(s.Deadline()) {
		s.SetDeadline(m.Deadline())
	}
	s.SetReplies(append(s.Replies(), reply))
	s.SetWakeAt(now)
}

// Wake sends the inspects' RequestItemList, or answers them stale at their
// deadline. It is the first call of the kernel's wake. A send error ends the
// loop. Off: nothing.
func (i *Inspect) Wake(now time.Time) error {
	if i == nil {
		return nil
	}
	s := &i.state
	if len(s.Replies()) == 0 {
		return nil
	}
	if !now.Before(s.Deadline()) {
		i.answer(now, true)
		return nil
	}
	if s.Asked() || now.Before(s.WakeAt()) {
		return nil
	}
	if i.held() {
		s.SetWakeAt(now.Add(time.Second / botclient.FrameRate))
		return nil
	}
	var a botclient.Action
	a.SetKind(botclient.ActItemList)
	a.SetPayload(botwire.EncodeRequestItemList())
	sent, err := i.send(a, now)
	if err != nil {
		return err
	}
	if s.SetAsked(sent); !sent {
		s.SetWakeAt(now.Add(time.Second / botclient.FrameRate))
	}
	return nil
}

// Due is when the loop must wake for the inspects: at the retry while the
// request still has to go out, else at the deadline. Off: none.
func (i *Inspect) Due() (time.Time, bool) {
	if i == nil {
		return time.Time{}, false
	}
	return i.state.Due()
}

// Listed is the answer of an ItemList, applied at now: the inspects waiting
// get the model fresh. It runs first on the inventory arm, before the
// shadow's mana stamps are restamped. Off: nothing.
func (i *Inspect) Listed(now time.Time) {
	if i != nil {
		i.answer(now, false)
	}
}

// End is the session's end: an inspect still waiting gets the model as it
// stands. Off: nothing.
func (i *Inspect) End(now time.Time) {
	if i != nil {
		i.answer(now, true)
	}
}

// held reports whether the request must wait:
//   - a Logout is asked or awaits its answer, or Appearing is still due after
//     a loading-screen teleport: until then the bot sends nothing else, as a
//     client on a loading screen asks for no inventory;
//   - a shop or market visit is under way: the visit takes the next ItemList
//     as its purchase's answer, so an inspect's ItemList would end it early.
//     The visit's own ItemList answers the inspect fresh, else the deadline
//     answers it stale.
func (i *Inspect) held() bool {
	l := i.logout
	return i.appearing != nil && i.appearing() || l != nil && (l.Requested || l.Pending) ||
		i.hooks.Shop != nil && i.hooks.Shop() || i.hooks.Market != nil && i.hooks.Market()
}

// answer answers every inspect waiting with the model at now.
func (i *Inspect) answer(now time.Time, stale bool) {
	s := &i.state
	if len(s.Replies()) == 0 {
		return
	}
	in := i.inspection(now, stale)
	for n, r := range s.Replies() {
		if n > 0 {
			in.Items, in.Effects, in.Valuables = slices.Clone(in.Items), slices.Clone(in.Effects), slices.Clone(in.Valuables)
			in.Workshop, in.Project = in.Workshop.Clone(), in.Project.Clone()
		}
		r <- in
	}
	i.state = botclient.InspectState{}
}

// inspection is the world model at now as an Inspection.
func (i *Inspect) inspection(now time.Time, stale bool) botclient.Inspection {
	w := i.w
	s := &w.Self
	in := botclient.Inspection{
		At: now, Stale: stale,
		ClassID: s.ClassID, Level: s.Level, HP: s.HP, MaxHP: s.MaxHP, MP: s.MP, MaxMP: s.MaxMP, CP: s.CP, MaxCP: s.MaxCP,
		Load: s.Load, MaxLoad: s.MaxLoad, WeightPenalty: botclient.WeightBand(s.Load, s.MaxLoad),
		GradePenalty: w.GradePenalty(), Expertise: w.Skills[botclient.ExpertiseSkill].Level,
		DeathPenalty: s.DeathPenalty, RunSpeed: s.RunSpeed,
	}
	in.Items = make([]botclient.Item, 0, len(w.Inventory.Items))
	for _, it := range w.Inventory.Items {
		in.Items = append(in.Items, it)
	}
	slices.SortFunc(in.Items, func(a, b botclient.Item) int { return cmp.Compare(a.ObjectID, b.ObjectID) })
	in.Effects = make([]botclient.Effect, 0, len(w.Buffs))
	for id, end := range w.Buffs {
		e := botclient.Effect{SkillID: id, Level: w.BuffLevels[id], Permanent: end.IsZero()}
		if !e.Permanent {
			e.Left = max(end.Sub(now), 0)
		}
		in.Effects = append(in.Effects, e)
	}
	slices.SortFunc(in.Effects, func(a, b botclient.Effect) int { return cmp.Compare(a.SkillID, b.SkillID) })
	h := &i.hooks
	if h.Valuables != nil {
		in.Valuables = h.Valuables()
	}
	if h.Workshop != nil {
		if v, ok := h.Workshop(now); ok {
			in.Workshop = &v
		}
	}
	if h.Project != nil {
		if v, ok := h.Project(); ok {
			in.Project = &v
		}
	}
	if h.Shadow != nil {
		if v, ok := h.Shadow(now); ok {
			in.Shadow = &v
		}
	}
	return in
}
