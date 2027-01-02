package death

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// The raised bot gets clear (#1701, docs/parties/members.md, "Events"). A bot
// raised where it fell stood there until the monsters killed it again: the spot
// pick waits for the combat stance to end, a party member never picks, and every
// rule that moves it ranks below the fight rules. Its party members beside it
// stayed in the same pack once it had gone, so a member whose leader left for where
// the member's own scroll goes, goes after it the same way (#1732,
// docs/party-member-deaths.md).

const (
	// raisedWindow is how long after a raise the bot still sets out to get
	// clear.
	raisedWindow = 5 * time.Minute
	// raisedClear is how far from where it was raised the bot is clear.
	raisedClear = 2000
	// raisedPack is how many monsters are too many for a bot that stands alone;
	// each living member of its party near takes one more.
	raisedPack = 2
	// raisedFriends is how near a living member of the bot's party stands with
	// it.
	raisedFriends = 900
	// raisedStandSettle is the wait after standing up before the Scroll of Escape
	// (the server queues an item cast behind the stand-up,
	// item_skill_cast.go itemAICastBusy).
	raisedStandSettle = 3 * time.Second
)

// risen is what rule "leave" takes the bot away from: the life of a bot a player
// raised where it fell, or a member's whose leader went home without it; zero for
// any other.
type risen struct {
	on bool
	// after is set for a member going after its leader: it reads its scroll
	// whatever stands about it, and never walks (rule "follow" does).
	after bool
	// was is the raised life the going after took over, not yet set out, zero
	// for none: it goes on once the going after ends (endAfter).
	was wasRaised
	// at is when it was raised, or its leader left, from where.
	at   time.Time
	from botclient.Point
	// means is how the bot set out to get clear, "" for not yet: once set out it
	// goes on until it is, whatever the monsters do.
	means string
	// asked is when its Scroll of Escape went out, zero for none; spent is set
	// once one it read took it nowhere or had its cast cut: it walks from there.
	asked time.Time
	spent bool
}

// wasRaised is a raised life that has not set out yet: when it rose, and where.
type wasRaised struct {
	at   time.Time
	from botclient.Point
}

// The means a raised bot gets clear by, the "means" of its INFO record.
const (
	clearByScroll = "scroll"
	clearOnFoot   = "walk"
)

// Leave is the rule "leave", right after "raise": a bot raised where it fell
// gets clear of monsters that are too many for it (Overrun) by the Scroll of
// Escape it carries, which damage does not break (server cast/controller.go:
// InterruptOnDamage stops magic casts only), else by walking to the nearest
// town. It ranks over the fight rules, so the bot does not stand and fight where
// it died, and under "raise", so a bot that can raise a corpse does so first.
// Once it set out it holds every later rule until it is clear: raisedClear from
// where it rose, teleported (Warped), arrived in the town it walks to, or with no
// way there. It walks only while a run can end the fight (view.MayFlee): with an
// attacker as fast as it on it, the fight rules keep the turn. Raised with no such
// monsters about, it rests and plays on where it lies, and sets out if they come
// within raisedWindow.
//
// A member going after its leader (goAfter) reads its scroll at once, with
// monsters about or none: it does not stay to fight for a party that has gone. With
// the scroll gone, or one cast cut or gone nowhere, or the leader back in sight or
// its loss over, the going after ends: a raised life it took over goes on, else the
// later rules keep the turn and rule "follow" walks it.
//
// Pacing: one UseItem (the server's cast, then the item's reuse; a repeat only
// after escapeRetry with no cast running, and then it walks), else one walker
// move per decision through the frame pacer. Off: no match.
func (d *Death) Leave(now time.Time) (Action, bool) {
	if d == nil || !d.risen.on || d.w.Self.Dead {
		return Action{}, false
	}
	r, s := &d.risen, &d.w.Self
	if r.after && (d.lead.Lost.IsZero() || d.lead.Seen) {
		return d.endAfter(now)
	}
	p := s.Position(now)
	if dist2(p, r.from) > raisedClear*raisedClear || r.means == "" && now.Sub(r.at) >= raisedWindow {
		if r.after {
			return d.endAfter(now)
		}
		d.risen = risen{}
		return Action{}, false
	}
	if !r.asked.IsZero() {
		if d.Recalling(now) {
			return Action{}, true
		}
		r.asked, r.spent = time.Time{}, true
	}
	if r.means == "" && !r.after && !d.overrunSelf(now) {
		return Action{}, false
	}
	if !r.spent {
		if it, ok := d.w.Inventory.ByTemplate(scrollOfEscape); ok {
			d.setOut(clearByScroll, now)
			switch {
			case s.Sitting:
				return d.stand.Action(now), true
			case s.Casting(now) || now.Sub(d.stoodSince()) < raisedStandSettle:
				return Action{}, true
			}
			return view.UseItemAction(it), true
		}
	}
	if r.after {
		return d.endAfter(now)
	}
	var town *botclient.Point
	if d.nearestTown != nil {
		town = d.nearestTown(p)
	}
	if town == nil || d.walker == nil || !view.MayFlee(d.w, d.persona, now) {
		return Action{}, false
	}
	d.setOut(clearOnFoot, now)
	a, st := d.walker.GoTo(*town, walk.Slop, walk.Place, now)
	if st != walk.Walking {
		// Arrived, or no way there: nothing more takes it anywhere.
		d.risen = risen{}
		return Action{}, false
	}
	return a, true
}

// endAfter ends the going after its leader, and goes on with the raised life it
// took over, if any, in the same decision. The time gone after does not count
// against raisedWindow. A scroll read is carried over: one still casting holds the
// later rules, and one spent leaves the walk.
func (d *Death) endAfter(now time.Time) (Action, bool) {
	r := d.risen
	if r.was.at.IsZero() {
		d.risen = risen{}
		return Action{}, false
	}
	d.risen = risen{on: true, at: r.was.at.Add(now.Sub(r.at)), from: r.was.from, asked: r.asked, spent: r.spent}
	return d.Leave(now)
}

// CastCut is the handler "raisedCut": the bot's own cast stopped before it hit
// (MagicSkillCanceled: a stun, sleep or paralysis, hooks_cc.go abortCastStart). A
// raised bot's recall under way ends with it, so the bot walks or fights instead
// of standing out escapeRetry. Off: nothing.
func (d *Death) CastCut(e botclient.MagicSkillCanceled, _ time.Time) {
	if d == nil || e.CasterID != d.w.Self.ObjectID || d.risen.asked.IsZero() {
		return
	}
	d.risen.asked, d.risen.spent = time.Time{}, true
}

// Warped is the handler "raisedWarp" of the bot's own warp: behind a loading
// screen (not Fast) a raised bot is clear, by its recall or anything else, however
// near it lands. Off: nothing.
func (d *Death) Warped(e facts.OwnWarp, _ time.Time) {
	if d != nil && !e.Fast {
		d.risen = risen{}
	}
}

// goAfter arms rule "leave" for a join member whose bot leader left by a teleport
// its own Scroll of Escape follows (Hooks.FollowsHome), under attack as not: a
// raised leader reads its scroll beside a pack, and a member that stayed in it died
// there (#1732). A bot with karma, in a combat zone or already on its way out is
// left as it is; a raised life not yet set out is kept for after (endAfter), which
// a member with no scroll comes to at once. Off: nothing.
func (d *Death) goAfter(landing botclient.Point, now time.Time) {
	if d.risen.means != "" || d.w.Self.Karma > 0 || d.combatZone ||
		d.hooks.FollowsHome == nil || !d.hooks.FollowsHome(landing, now) {
		return
	}
	was := d.risen.was
	if d.risen.on && !d.risen.after {
		was = wasRaised{at: d.risen.at, from: d.risen.from}
	}
	d.risen = risen{on: true, after: true, was: was, at: now, from: d.w.Self.Position(now)}
}

// setOut notes that the bot gets clear by means, and writes the INFO record of it
// once, and again where the scroll gave way to the walk.
func (d *Death) setOut(means string, now time.Time) {
	r := &d.risen
	if r.means == means {
		return
	}
	r.means = means
	w := d.w
	p := w.Self.Position(now)
	msg := "bot: leaving after the raise"
	if r.after {
		msg = "bot: leaving after its leader"
	}
	d.info(msg, "character", w.Self.Name, "means", means,
		"monsters", d.threats(p, true, now), "members_near", d.friends(p, now),
		"raised_s", int(now.Sub(r.at).Seconds()), "hp", w.Self.HP, "max_hp", w.Self.MaxHP,
		"mp", w.Self.MP, "max_mp", w.Self.MaxMP, "party", w.Party.In())
}

// Recalling reports whether the Scroll of Escape a raised bot read is under way
// at now: its cast runs, or less than escapeRetry, longer than the cast, has
// passed since it was asked. Rule "escape" and the combat heal and flee hold with
// it: the server queues a move or a cast sent mid-cast and runs it at the cast's
// end, and a skill asked while the UseItem still waits out a swing drops it
// (item_skill_cast.go deferItemAICast). Off: no.
func (d *Death) Recalling(now time.Time) bool {
	if d == nil || !d.risen.on || d.risen.asked.IsZero() {
		return false
	}
	return d.w.Self.Casting(now) || now.Sub(d.risen.asked) < escapeRetry
}

// MustLeave reports whether the bot was raised where it fell and has monsters too
// many for it about at now, so rule "leave" takes it away: a raiser does not
// stand out a corpse's pack then. Off: no.
func (d *Death) MustLeave(now time.Time) bool {
	return d != nil && d.risen.on && d.overrunSelf(now)
}

// Overrun reports whether the monsters whose aggro range covers at are too many
// for a bot lying or standing there with helpers beside it who are no row of this
// bot's party and the living members of its party near: the raiser asks it of a
// corpse before it raises it (#1701). Without a travel map nothing is known. Off:
// no.
func (d *Death) Overrun(at botclient.Point, helpers int, now time.Time) bool {
	return d != nil && d.threats(at, false, now) >= raisedPack+helpers+d.friends(at, now)
}

// overrunSelf is Overrun of the bot itself, which counts its attackers too.
func (d *Death) overrunSelf(now time.Time) bool {
	p := d.w.Self.Position(now)
	return d.threats(p, true, now) >= raisedPack+d.friends(p, now)
}

// threats counts the live monsters in sight whose aggro range covers at and,
// attackers set, those hitting the bot, each once.
func (d *Death) threats(at botclient.Point, attackers bool, now time.Time) int {
	var travel *botclient.TravelMap
	if d.cfg != nil {
		travel = d.cfg.Travel
	}
	n := 0
	for id, o := range d.w.Objects {
		if o.Kind != botclient.KindNPC || o.Dead || o.Summon || !o.Attackable {
			continue
		}
		if attackers && d.w.Attacking(id, now) {
			n++
			continue
		}
		if travel == nil {
			continue
		}
		if r := int64(travel.AggroOf(o.NPCID)); r > 0 && dist2(o.Position(now), at) <= r*r {
			n++
		}
	}
	return n
}

// friends counts the living members of the bot's party within raisedFriends of
// at, itself not among them.
func (d *Death) friends(at botclient.Point, now time.Time) int {
	n := 0
	for id, m := range d.w.Party.Members {
		if id == d.w.Self.ObjectID || m.HP <= 0 {
			continue
		}
		var pos botclient.Point
		switch o := d.w.Object(id); {
		case o != nil:
			pos = o.Position(now)
		case !m.PosAt.IsZero():
			pos = m.Pos
		default:
			continue
		}
		if dist2(pos, at) <= raisedFriends*raisedFriends {
			n++
		}
	}
	return n
}

// stoodSince is when the bot last stood up, zero for a brain that keeps none.
func (d *Death) stoodSince() time.Time {
	if d.stoodAt == nil {
		return time.Time{}
	}
	return d.stoodAt()
}

// rose arms the life after an accepted raise at now. A bot with karma, which the
// towns' guards attack, and one in a combat zone are left as they were.
func (d *Death) rose(now time.Time) {
	d.risen = risen{}
	if d.w.Self.Karma > 0 || d.combatZone {
		return
	}
	d.risen = risen{on: true, at: now, from: d.w.Self.Position(now)}
}
