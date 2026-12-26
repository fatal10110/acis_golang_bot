package botclient

import (
	"cmp"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// What the recipe drive (#1552, docs/recipe-drive.md) shares between its organizer and the new
// brain's bots, kept in the store registry beside the market board: the board the organizer
// publishes (DriveBoard) and the recipe scrolls the bots report they hold (NoteHeld). Nothing
// here is read by the present brain: with no board published (the drive off, the default) the new
// brain's workshops and bots behave as they did.

// DriveAsk is a recipe the drive wants the workshops to ask the scroll of, fewer than
// DriveKnowers of them knowing it.
type DriveAsk struct {
	// Scroll is the recipe item, Recipe its id and Level the Create Item level it needs.
	Scroll, Recipe, Level int32
	// Workshops is how many workshops ask for the scroll: the knowers still missing.
	Workshops int
	// Worth is the adena a workshop that has no target for it posts for the scroll (the product's
	// reference price times its yield), capped by the persona's RecipeValueMax.
	Worth int64
}

// DriveBoard is what the organizer publishes each pass: the missing recipes of the drive, the one
// workshops ask for first the first, and the monsters its sources are. A published board is never
// changed.
type DriveBoard struct {
	Asks []DriveAsk
	// Watch are the monster templates of the drive's sources the bots report their kill times
	// against (Status.OrderKills), on the spots they pass the fight model at.
	Watch []int32
	// Parts are the items of the parts of recipes a workshop that reads the board knows (#1575): a
	// workshop posts the want of one only when the craft step makes its piece with it (the market's
	// wantPieces), and the drive hunts a part a workshop wants.
	Parts []int32
}

// Managed reports whether scroll is a recipe of the drive: a workshop posts its want only if the
// drive assigned it (Assign).
func (b *DriveBoard) Managed(scroll int32) bool {
	return b != nil && slices.ContainsFunc(b.Asks, func(a DriveAsk) bool { return a.Scroll == scroll })
}

// HasPart reports whether item is the part of a recipe the drive may hunt a part of.
func (b *DriveBoard) HasPart(item int32) bool { return b != nil && slices.Contains(b.Parts, item) }

// Watches reports whether npc is a monster of the drive's sources.
func (b *DriveBoard) Watches(npc int32) bool { return b != nil && slices.Contains(b.Watch, npc) }

// ReadsDrive reports whether the workshop of a RosterEntry reads the drive's board: only such a
// workshop asks for a recipe (Assign), the others, which never read the board, are not askers.
func (r *RosterEntry) ReadsDrive() bool { return r.readsDrive }

// SetReadsDrive sets the readsDrive of a RosterEntry.
func (r *RosterEntry) SetReadsDrive(val bool) { r.readsDrive = val }

// Assign gives each workshop of roster the recipe it asks for: in the order of Asks, each takes the
// first Workshops of the workshops, by owner, that read the board (ReadsDrive), lack the recipe, have
// the Create Item level for it and have none yet; a workshop is assigned one recipe, so the workshops ask for different ones. The
// answer is the scroll by owner. Every workshop that reads the same board and roster computes the
// same, so no one coordinates them.
func (b *DriveBoard) Assign(roster []RosterEntry) map[int32]int32 {
	if b == nil || len(b.Asks) == 0 {
		return nil
	}
	rs := slices.SortedFunc(slices.Values(roster), func(x, y RosterEntry) int { return cmp.Compare(x.owner, y.owner) })
	out := make(map[int32]int32)
	for _, a := range b.Asks {
		n := a.Workshops
		for i := range rs {
			if n <= 0 {
				break
			}
			e := &rs[i]
			if _, taken := out[e.owner]; taken || !e.readsDrive || slices.Contains(e.book, a.Recipe) || e.createItem < a.Level {
				continue
			}
			out[e.owner] = a.Scroll
			n--
		}
	}
	return out
}

// driveBoard is the registry's drive state: the board the organizer published (an atomic pointer,
// the organizer writing and the brains reading) and the scrolls the bots hold (mu's).
type driveBoard struct {
	board atomic.Pointer[DriveBoard]
	mu    sync.Mutex
	held  map[int32]heldScrolls
}

// heldScrolls are the recipe scrolls a bot reported it carries or stores, and when.
type heldScrolls struct {
	scrolls []int32
	at      time.Time
}

// HeldTTL is how long a bot's report of the scrolls it holds counts: it renews it while it holds them.
const HeldTTL = 15 * time.Minute

// SetDrive publishes the drive's board; nil withdraws it (the drive off). The board is shared:
// the caller never changes it afterwards.
func (r *StoreRegistry) SetDrive(b *DriveBoard) { r.drive.board.Store(b) }

// Drive is the published board, nil for none.
func (r *StoreRegistry) Drive() *DriveBoard { return r.drive.board.Load() }

// NoteHeld records that bot owner holds the recipe scrolls held, carried or stored in its private
// warehouse, at now; none clears the record. A bot renews it every time it looks, and a record not
// renewed within HeldTTL stops counting: a bot that went offline holds its scrolls out of reach.
func (r *StoreRegistry) NoteHeld(owner int32, held []int32, now time.Time) {
	d := &r.drive
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(held) == 0 {
		delete(d.held, owner)
		return
	}
	if d.held == nil {
		d.held = make(map[int32]heldScrolls)
	}
	held = slices.Compact(slices.Sorted(slices.Values(held)))
	d.held[owner] = heldScrolls{scrolls: held, at: now}
}

// HeldScrolls are the recipe scrolls the bots hold at now, a unit of each scroll a bot reports: the
// scroll sale takes one a visit out of a warehouse (docs/new-brain/project.md).
func (r *StoreRegistry) HeldScrolls(now time.Time) map[int32]int {
	d := &r.drive
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make(map[int32]int)
	for owner, h := range d.held {
		if now.Sub(h.at) >= HeldTTL {
			delete(d.held, owner)
			continue
		}
		for _, s := range h.scrolls {
			out[s]++
		}
	}
	return out
}

// DropShareOf is the share of its drops a monster of level mob gives a killer of level killer
// (dropShare, the server's level rule): the organizer's copy (botparty.DropShare) is held to it.
func DropShareOf(killer, mob int) float64 { return dropShare(killer, mob) }
