package botclient

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The panel's inspect (#437): a one-off request in the Bot's mailbox that
// the session's brain answers with what its world model holds of the
// inventory, the worn gear, the penalties, the effects, the valuables
// ledger, a workshop's market state and the open recipe project. The brain asks
// the server for the inventory once (RequestItemList) and answers once the
// ItemList that follows is applied, or with the model as it stands, marked
// stale, at the request's deadline: the server leaves the request
// unanswered while a shop or warehouse window is open
// (network/client_ingame.go handleRequestItemList, inventoryDisabled).
// Nothing of it is kept: the Inspection is built, handed over and dropped.

// ErrOffline answers an inspect while no session's brain runs: between
// sessions there is no world model to read.
var ErrOffline = errors.New("bot offline")

// Inspection is what a session's brain held of its character when it
// answered an inspect (Bot.Inspect). Items, Effects and the slices in it
// are the receiver's own.
type Inspection struct {
	// At is when it was taken, on the bot's clock.
	At time.Time
	// Stale is set when no ItemList came between the request and its
	// deadline: Items are the inventory as the model last held it.
	Stale bool
	// Items are the carried items, worn ones included, by object id.
	Items []Item
	// Effects are the bot's own effects (AbnormalStatusUpdate) by skill
	// id, Left counted from At.
	Effects []Effect
	// ClassID and Level are the character's class and level.
	ClassID, Level int32
	// HP, MP and CP are the vitals the server gave last, against their
	// maximums.
	HP, MaxHP, MP, MaxMP, CP, MaxCP int32
	// Load and MaxLoad are the carried weight and the weight limit, and
	// WeightPenalty the weight band (weightBand), as in Status.
	Load, MaxLoad, WeightPenalty int32
	// GradePenalty is set while the server holds the grade penalty
	// (skill 4267), and Expertise is the Expertise skill's level: the
	// highest crystal grade worn without it.
	GradePenalty bool
	Expertise    int32
	DeathPenalty int32
	// RunSpeed is the run speed the server gave last, its penalties
	// applied.
	RunSpeed int32
	// Valuables are the entries of a merchant's valuables ledger by
	// template and enchant; none for a bot whose ValuablePolicy is off.
	Valuables []HeldValuable
	// Workshop is the market state of a bot that plays the workshop, nil
	// for one that does not; Project is any bot's open recipe project, nil
	// for none (docs/crafter-market.md section 9).
	Workshop *WorkshopInspection
	Project  *ProjectInspection
	// Shadow is the worn shadow weapon's rental, nil for none
	// (docs/multisell.md section 3).
	Shadow *ShadowInspection
}

// HeldValuable is one entry of a merchant's valuables ledger
// (docs/valuables/ledger.md "Entries and units"): the item, its units
// carried and stored as the last decision derived them, its unsold rounds,
// its ask of one unit, and whether the cap released it to the store.
type HeldValuable struct {
	TemplateID      int32
	Enchant         int32
	Carried, Stored int64
	Rounds          int
	Ask             int64
	Released        bool
}

// Inspect hands an inspect to the running session's brain and returns the
// channel its one Inspection comes on. The brain answers by wait from now
// at the latest, stale when the server's ItemList did not come by then;
// the channel closes without a value when the bot stops first. It never
// waits for the bot: a full mailbox answers ErrBusy, a stopped bot
// ErrStopped, and a bot between sessions ErrOffline.
func (b *Bot) Inspect(wait time.Duration) (<-chan Inspection, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case b.stopped:
		return nil, ErrStopped
	case !b.inSession:
		return nil, ErrOffline
	}
	m := mail{inspect: make(chan Inspection, 1), deadline: b.cfg.Clock.Now().Add(wait)}
	select {
	case b.link.mail <- m:
		return m.inspect, nil
	default:
		return nil, ErrBusy
	}
}

// inspectState are the inspects the brain has not answered yet. They
// share one RequestItemList: asked is set once it went out, wakeAt is when
// the next try to send it is due, and deadline is the earliest of theirs.
type inspectState struct {
	replies          []chan<- Inspection
	deadline, wakeAt time.Time
	asked            bool
}

// due is when the loop must wake for the inspects: at wakeAt while the
// request still has to go out (the frame bucket may hold it), else at the
// deadline; ok is false while none waits.
func (s *inspectState) due() (t time.Time, ok bool) {
	if len(s.replies) == 0 {
		return time.Time{}, false
	}
	if !s.asked && s.wakeAt.Before(s.deadline) {
		return s.wakeAt, true
	}
	return s.deadline, true
}

// inspectAsked takes the inspect of m at now. One whose deadline passed
// (it waited in the mailbox between sessions) is answered at once and
// sends nothing; the others wait for the loop's next wake, which sends the
// one RequestItemList they share.
func (b *Brain) inspectAsked(m mail, now time.Time) {
	if !now.Before(m.deadline) {
		m.inspect <- b.inspection(now, true)
		return
	}
	s := &b.inspect
	if len(s.replies) == 0 || m.deadline.Before(s.deadline) {
		s.deadline = m.deadline
	}
	s.replies = append(s.replies, m.inspect)
	s.wakeAt = now
}

// inspectWake sends the inspects' RequestItemList, or answers them stale
// at their deadline. RequestItemList has no server gate (gateNone): the
// frame bucket bounds it, one per inspect at most, and the panel bounds the
// inspects (one per bot in flight, a cooldown, a global cap). While
// inspectHeld the request waits, retried at the frame rate until the
// deadline.
func (b *Brain) inspectWake(now time.Time) error {
	s := &b.inspect
	if len(s.replies) == 0 {
		return nil
	}
	if !now.Before(s.deadline) {
		b.answerInspect(now, true)
		return nil
	}
	if s.asked || now.Before(s.wakeAt) {
		return nil
	}
	if b.inspectHeld() {
		s.wakeAt = now.Add(time.Second / frameRate)
		return nil
	}
	sent, err := b.send(Action{kind: actItemList, payload: botwire.EncodeRequestItemList()}, now)
	if err != nil {
		return err
	}
	if s.asked = sent; !sent {
		s.wakeAt = now.Add(time.Second / frameRate)
	}
	return nil
}

// inspectHeld reports whether the inspect's RequestItemList must wait:
//   - a Logout is asked or awaits its answer, or Appearing is still due
//     after a loading-screen teleport: until then the bot sends nothing
//     else (wake), as a client on a loading screen asks for no inventory;
//   - a shop or market visit is under way: the server answers a purchase
//     with an ItemList too (network/merchant.go buildItemList), and the
//     visit takes the next ItemList as its purchase's answer (shopEvent,
//     marketEvent), so an inspect's ItemList would end it early. The
//     visit's own ItemList answers the inspect fresh (handle), else the
//     deadline answers it stale.
func (b *Brain) inspectHeld() bool {
	l := &b.logout
	return b.appearing || l.requested || l.pending || b.shop.v.active() || b.market.active()
}

// answerInspect answers every inspect waiting with the model at now.
func (b *Brain) answerInspect(now time.Time, stale bool) {
	s := &b.inspect
	if len(s.replies) == 0 {
		return
	}
	in := b.inspection(now, stale)
	for i, r := range s.replies {
		if i > 0 {
			in.Items, in.Effects, in.Valuables = slices.Clone(in.Items), slices.Clone(in.Effects), slices.Clone(in.Valuables)
			in.Workshop, in.Project = in.Workshop.clone(), in.Project.clone()
		}
		r <- in
	}
	*s = inspectState{}
}

// inspection is the world model at now as an Inspection.
func (b *Brain) inspection(now time.Time, stale bool) Inspection {
	w := b.world
	s := &w.Self
	in := Inspection{
		At: now, Stale: stale,
		ClassID: s.ClassID, Level: s.Level, HP: s.HP, MaxHP: s.MaxHP, MP: s.MP, MaxMP: s.MaxMP, CP: s.CP, MaxCP: s.MaxCP,
		Load: s.Load, MaxLoad: s.MaxLoad, WeightPenalty: weightBand(s.Load, s.MaxLoad),
		GradePenalty: w.gradePenalty(), Expertise: w.Skills[expertiseSkill].Level,
		DeathPenalty: s.DeathPenalty, RunSpeed: s.RunSpeed,
	}
	in.Items = make([]Item, 0, len(w.Inventory.Items))
	for _, it := range w.Inventory.Items {
		in.Items = append(in.Items, it)
	}
	slices.SortFunc(in.Items, func(a, b Item) int { return cmp.Compare(a.ObjectID, b.ObjectID) })
	in.Effects = make([]Effect, 0, len(w.Buffs))
	for id, end := range w.Buffs {
		e := Effect{SkillID: id, Level: w.BuffLevels[id], Permanent: end.IsZero()}
		if !e.Permanent {
			e.Left = max(end.Sub(now), 0)
		}
		in.Effects = append(in.Effects, e)
	}
	slices.SortFunc(in.Effects, func(a, b Effect) int { return cmp.Compare(a.SkillID, b.SkillID) })
	in.Valuables = b.heldValuables()
	if w, ok := b.workshopInspection(now); ok {
		in.Workshop = &w
	}
	if p, ok := b.projectInspection(); ok {
		in.Project = &p
	}
	if r, ok := b.shadowInspection(now); ok {
		in.Shadow = &r
	}
	return in
}

// heldValuables are the valuables ledger's entries by template and
// enchant, none while the policy is off.
func (b *Brain) heldValuables() []HeldValuable {
	v := b.cfg.valuables
	if !b.persona.Valuables.Enabled || v == nil || len(v.entries) == 0 {
		return nil
	}
	held := make([]HeldValuable, 0, len(v.entries))
	for k, e := range v.entries {
		held = append(held, HeldValuable{
			TemplateID: k.template, Enchant: int32(k.enchant), Carried: e.carried, Stored: e.stored,
			Rounds: e.rounds, Ask: e.ask, Released: e.released,
		})
	}
	slices.SortFunc(held, func(a, b HeldValuable) int {
		return cmp.Or(cmp.Compare(a.TemplateID, b.TemplateID), cmp.Compare(a.Enchant, b.Enchant))
	})
	return held
}

// Body part masks the gear model leaves alone, as a template's slot
// carries them (model/item/item.go Slot): the pet slots are negative
// sentinels, and "chest,legs" is a mask of two parts.
const (
	partNone      int32 = 0
	partUnderwear int32 = 0x0001
	partChestLegs int32 = partChest | partLegs
	partBack      int32 = 0x2000
	partFace      int32 = 0x010000
	partAllDress  int32 = 0x020000
	partHair      int32 = 0x040000
	partHairAll   int32 = 0x080000
	partWolf      int32 = -100
	partHatchling int32 = -101
	partStrider   int32 = -102
	partBabyPet   int32 = -103
)

// bodySlotNames name every body part mask ItemList can report (bodyParts,
// model/item/item.go slotNames). ItemList reports a template's mask, not
// the side an earring or ring is worn on: the one-side masks name a
// template of one side only, which the datapack does not ship.
var bodySlotNames = map[int32]string{
	partNone: "none", partUnderwear: "underwear",
	partREar: "right earring", partLEar: "left earring", partLREar: "earring", partNeck: "necklace",
	partRFinger: "right ring", partLFinger: "left ring", partLRFinger: "ring",
	partHead: "head", partRHand: "weapon", partLHand: "shield", partGloves: "gloves",
	partChest: "chest", partLegs: "legs", partChestLegs: "chest and legs", partFeet: "feet", partBack: "back",
	partLRHand: "two-handed weapon", partFullArmor: "full armor", partFace: "face", partAllDress: "full dress",
	partHair: "hair", partHairAll: "hair and face",
	partWolf: "wolf", partHatchling: "hatchling", partStrider: "strider", partBabyPet: "baby pet",
}

// BodySlotName names the body part mask of a worn Item (Item.BodySlot).
func BodySlotName(mask int32) string {
	if n, ok := bodySlotNames[mask]; ok {
		return n
	}
	return fmt.Sprintf("slot %#x", mask)
}
