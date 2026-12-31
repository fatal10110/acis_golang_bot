package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// The kernel's walker and sit/stand toggle (docs/new-brain.md section 1, layer
// 0: walk is below every feature, and no entry of the table is its own). One
// of each belongs to a brain, whichever features it names, and the features
// that walk or stand the bot up (combat first, then spots, rest, spoil, idle,
// errands) take them from here, in their wire calls: the first call builds
// the walker and registers what the kernel calls on it, per
// internal/brain/walk/doc.go:
//
//   - Observe in the template slot "walk" of every event kind's before list;
//   - BeginDecision as the call "walkAsked" before the decision's rules;
//   - Sent in the sent list ("walkSent"), for every kind;
//   - WakeAt and SpendWake as a wake source.
//
// The toggle's settle window is the kernel's too, registered on the first
// call of either (kernelWire), whichever features the brain names: the
// handler "toggled" ends it on the server's ChangeWaitType of the bot, and
// the sent hook "walkSent" opens it when an ActSitStand goes out (the walker's
// own Sent runs there once it is built). A second toggle at the next decision
// would undo the first, so no feature may leave the window unopened.
//
// The walker's hooks to features above it are late bound: the hook the
// walker holds forwards to a field of walkLate, which the feature that owns
// the fact sets in its own wire call, and a nil field is that feature off
// (walk.Hooks).

// walkLate are the walker's hooks that a feature above combat sets
// (walk.Hooks: karma and siege areas, the store's stand-up time, the siege
// taken part in, the spot's dry mark and ground with a way out); nil is the
// feature off.
type walkLate struct {
	KarmaArea func(pos, dest botclient.Point) func(x, y int) bool
	SiegeArea func(pos, dest botclient.Point, now time.Time) func(x, y int) bool
	StoodAt   func() time.Time
	InSiege   func() bool
	Dry       func()
	WayFrom   func(walk.NavPoint) bool
	GateFrom  func(walk.NavPoint) bool
}

// kernelParts are the kernel's values of one brain: built on the first call
// of walker or sitStand, read and written on the brain's goroutine only.
type kernelParts struct {
	walker *walk.Walker
	stand  kit.SitStand
	late   walkLate
	// wired is whether the kernel registered the toggle's handler and the
	// sent hook (kernelWire).
	wired bool
	// stoodAt is when the server last told the bot it stood up (the
	// ChangeWaitType of the bot to standing): the server queues an item cast
	// and a pickup behind the stand-up. The present brain keeps it for every
	// stand-up, which the store's own record (walkLate.StoodAt) refines.
	stoodAt time.Time
}

// kernelValues returns the brain's kernel parts, building the empty set on
// first use. It is held in the values of the brain's parts apart from any
// place's (the kernel is no entry of the table).
func (b *Brain) kernelValues() *kernelParts {
	const key = "kernel"
	if v, ok := b.parts.values[key]; ok {
		return v.(*kernelParts)
	}
	k := &kernelParts{}
	if b.parts.values == nil {
		b.parts.values = make(map[string]any)
	}
	b.parts.values[key] = k
	return k
}

// kernelWire registers what the kernel calls on the toggle and the walker,
// once, from the first wire call of walker or sitStand: the handler
// "toggled" (the server's answer ends the settle window) and the sent hook
// "walkSent" (a sent ActSitStand opens it, a sent frame of any kind goes to
// the walker once it is built).
func (b *Brain) kernelWire(k *kernelParts) {
	if k.wired {
		return
	}
	k.wired = true
	handleKind(b, "toggled", func(e botclient.ChangeWaitType, now time.Time) {
		if e.ObjectID == b.world.Self.ObjectID {
			k.stand.Settled()
			if e.Type == botclient.WaitStanding {
				k.stoodAt = now
			}
		}
	})
	b.supplySentEvery("walkSent", func(a botclient.Action, now time.Time) {
		if k.walker != nil {
			k.walker.Sent(a, now)
		}
		if a.Kind() == botclient.ActSitStand {
			k.stand.Sent(now)
		}
	})
}

// sitStand is the brain's one sit/stand toggle: the walker stands the bot up
// with it, and every feature that sits or stands it shares its settle window,
// so no two toggles go out within one. Like walker, the first call must come
// from an entry's wire.
func (b *Brain) sitStand() *kit.SitStand {
	k := b.kernelValues()
	b.kernelWire(k)
	return &k.stand
}

// stoodAt is when the bot last stood up: the store's record when the store set
// one (walkLate.StoodAt), else the kernel's own.
func (b *Brain) stoodAt() time.Time {
	k := b.kernelValues()
	if k.late.StoodAt != nil {
		return k.late.StoodAt()
	}
	return k.stoodAt
}

// walkHooks are the late-bound hooks a feature above sets (walkLate) for its
// own fields, in its wire call.
func (b *Brain) walkHooks() *walkLate { return &b.kernelValues().late }

// walker is the brain's walker, built on the first call, which must come from
// an entry's wire (it registers handlers, a call, a hook and a wake source,
// which an always part may not).
func (b *Brain) walker() *walk.Walker {
	k := b.kernelValues()
	b.kernelWire(k)
	if k.walker != nil {
		return k.walker
	}
	late := &k.late
	hooks := walk.Hooks{
		Stand: k.stand.Action,
		KarmaArea: func(pos, dest botclient.Point) func(x, y int) bool {
			if late.KarmaArea == nil {
				return nil
			}
			return late.KarmaArea(pos, dest)
		},
		SiegeArea: func(pos, dest botclient.Point, now time.Time) func(x, y int) bool {
			if late.SiegeArea == nil {
				return nil
			}
			return late.SiegeArea(pos, dest, now)
		},
		StoodAt: b.stoodAt,
		InSiege: func() bool { return late.InSiege != nil && late.InSiege() },
		Dry: func() {
			if late.Dry != nil {
				late.Dry()
			}
		},
		WayFrom:  func(p walk.NavPoint) bool { return late.WayFrom == nil || late.WayFrom(p) },
		GateFrom: func(p walk.NavPoint) bool { return late.GateFrom == nil || late.GateFrom(p) },
	}
	w := walk.New(b.world, b.clock, b.log, b.metrics, b.cfg.Nav, hooks)
	k.walker = w
	b.handleEvery("walk", w.Observe)
	// The bot's own teleport, for the features that answer it (the trip's end,
	// the idle anchor, the spot's arrival): the derived event runs inside the
	// TeleportToLocation's list, after the loot.
	handleKind(b, "ownWarp", func(e botclient.TeleportToLocation, now time.Time) {
		if e.ObjectID == b.world.Self.ObjectID {
			b.emit(facts.OwnWarp{Pos: e.Pos, Fast: e.Fast}, now)
		}
	})
	b.supplyCall("walkAsked", func(time.Time) { w.BeginDecision() })
	b.wakes = append(b.wakes, wakeSource{name: "walk", due: w.WakeAt, spend: w.SpendWake})
	b.swimTimes = w.TakeSwimTimes
	return w
}
