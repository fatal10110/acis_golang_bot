package warehouse

import (
	"cmp"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

const (
	// stashRetry is how long a half-speed stash that moved nothing (no keeper, a
	// full warehouse, the fee short, a refusal) holds the next one off: no stash
	// trip starts and no arrival stashes before it, so a bot that cannot stash does
	// not walk home every supply trip gap for it.
	stashRetry = time.Hour
	// adenaID is adena's template id; subCategoryQuest the item subcategory of
	// quest items.
	adenaID          int32  = 57
	subCategoryQuest uint16 = 3
)

// The half-speed stash (docs/items.md section 7, "Going home", #449): a farmer in the
// half-speed band (slowed) whose town visit sheds nothing but which carries kept items
// it does not use goes home (the supply trip's CauseStash) and deposits them in its
// own warehouse. Any supply trip's arrival in town stashes the same way while the bot
// is still slowed once its shop visit is over. The outcome is Status.Stash.

// StashArrival is a supply trip's arrival in town (the handler stashArrival of the
// derived event TownArrived): the stash is due, decided by the next rule. Off:
// nothing.
func (w *Warehouse) StashArrival() {
	if w != nil {
		w.stashDue = true
	}
}

// stashes reports whether the stash deposits carried item it: kept rather than sold
// or not sellable (Shop.Keep, an item the shop refused, gear from a trade or a grant)
// with no use of the bot's own, of a known weight above zero. Never a worn item,
// adena, a quest item, a valuable (the valuables ledger's, D33), what the keep hook
// keeps (the clan member's deposit, D17/D19), a supply, shot, potion or keep-set item
// (Shop.Uses), a recipe scroll kept for a sale to a workshop (#903: the sale needs it
// carried), a crafting item kept aside for a later hand-over (#1020), nor gear the bot
// wears next, falls back to or keeps for a set, but a piece of its spare set (#1040):
// the set it carries whole and does not wear goes to the warehouse once the bag is in
// the half-speed band.
func (w *Warehouse) stashes(it Item) bool {
	var weights map[int32]int32
	if w.d.Cfg != nil && w.d.Cfg.Travel != nil {
		weights = w.d.Cfg.Travel.Weights()
	} else {
		return false
	}
	if it.Equipped || it.TemplateID == adenaID || it.SubCategory == subCategoryQuest || weights[it.TemplateID] <= 0 {
		return false
	}
	h := &w.d.Hooks
	has := func(f func(Item) bool) bool { return f != nil && f(it) }
	byID := func(f func(int32) bool) bool { return f != nil && f(it.TemplateID) }
	return !w.d.Shop.Uses(it.TemplateID) && !byID(h.SaleScroll) && !byID(h.CraftAside) && !has(h.Valuable) &&
		!view.Hold(w.d.World, w.d.Persona, it).Keep && !has(h.Upgrade) && !has(h.FallsBack) &&
		(!has(h.KeepsForSet) || has(h.SpareSetPiece))
}

// StashRows are the rows of the items the stash deposits (stashes), the heaviest stack
// first, then by object id. With selling on (Shop.SellAt) it leaves what the shop
// visit sells (junk): the stash never deposits for 30 adena a row what a merchant
// would pay for. Off: none; with the shop feature off too, because the shop decides
// what the bot uses (supplies, shots, potions, the keep set) and the stash would bank them.
func (w *Warehouse) StashRows() []Row {
	if !w.on() || w.d.Shop == nil || w.d.Cfg == nil || w.d.Cfg.Travel == nil {
		return nil
	}
	weights := w.d.Cfg.Travel.Weights()
	var junk map[int32]Item
	if w.d.Persona.Shop.SellAt > 0 {
		junk = w.d.Shop.Junk()
	}
	var rows []Row
	for id, it := range w.d.World.Inventory.Items {
		if _, sold := junk[id]; !sold && w.stashes(it) {
			rows = append(rows, Row{TemplateID: it.TemplateID, Count: it.Count, Object: it.ObjectID})
		}
	}
	weight := func(r Row) int64 { return int64(weights[r.TemplateID]) * int64(max(r.Count, 1)) }
	slices.SortFunc(rows, func(a, c Row) int {
		return cmp.Or(cmp.Compare(weight(c), weight(a)), cmp.Compare(a.Object, c.Object))
	})
	return rows
}

// HasStash reports whether the bot carries kept items it does not use to deposit
// (supplytrip's Hooks.Stash). Off: false.
func (w *Warehouse) HasStash() bool { return w.on() && len(w.StashRows()) > 0 }

// stashHeld reports whether the last stash moved nothing less than stashRetry before
// now.
func (w *Warehouse) stashHeld(now time.Time) bool {
	r := w.stashed
	return r.Outcome != botclient.WarehouseNone && r.Outcome != botclient.WarehouseDone && now.Sub(r.At) < stashRetry
}

// StashOpen reports whether a stash trip may start at now: no stash is held and the
// travel map has warehouse keepers (supplytrip's Hooks.StashOpen). With none it
// records the stash as WarehouseUnreachable for the status, which holds it. Off:
// false.
func (w *Warehouse) StashOpen(now time.Time) bool {
	if !w.on() || w.stashHeld(now) {
		return false
	}
	if w.d.Cfg == nil || w.d.Cfg.Travel == nil || len(w.d.Cfg.Travel.Keepers()) == 0 {
		w.stashed = Result{Outcome: botclient.WarehouseUnreachable, At: now}
		return false
	}
	return true
}

// queueStash queues and starts the stash after a supply trip's arrival (stashDue),
// under rule "warehouse": once the shop visit and the preparation gate are over, the
// bot still slowed, no request running or queued ahead of the stash's and an open due,
// it deposits StashRows in its own warehouse at the nearest unmarked keeper within
// Warehouse.Reach of where it stands, as many rows as the adena past the valuables'
// fees pays the fee for, at most maxRows. Not slowed, with nothing to stash, held or
// back at a spot (a spot claimed but not reached yet still stashes), no stash runs.
// One that cannot start records its outcome (stashed).
//
// Pacing: the errand's own (rule "warehouse"): opens a minute apart, one deposit per
// open, links through the bypass gate.
func (w *Warehouse) queueStash(now time.Time) {
	if !w.stashDue || w.running || w.queue.ahead(SourceStash) || w.d.Shop.Active() || w.d.Trip.Preparing() ||
		!w.OpenDue(now) || now.Before(w.retryAt) {
		return
	}
	w.stashDue = false
	if w.atSpot() || !view.Slowed(w.d.World) || w.stashHeld(now) {
		return
	}
	rows := w.StashRows()
	if len(rows) == 0 {
		return
	}
	if w.d.Cfg == nil || w.d.Cfg.Travel == nil || len(w.d.Cfg.Travel.Keepers()) == 0 {
		w.stashed = Result{Outcome: botclient.WarehouseUnreachable, At: now}
		return
	}
	var fees int64
	if f := w.d.Hooks.ValuableFees; f != nil {
		fees = f()
	}
	n := max((int64(view.Carried(w.d.World, adenaID))-fees)/fee, 0)
	rows = rows[:min(int64(len(rows)), n, maxRows)]
	if len(rows) == 0 {
		w.stashed = Result{Outcome: botclient.WarehouseShort, At: now}
		return
	}
	req := Request{Deposit: rows, Anchor: w.d.World.Self.Position(now), Reach: w.d.Persona.Warehouse.Reach}
	// A spare set goes in with a look first while the warehouse is unknown, so its
	// contents hold the set and the gear plan never buys it again (#1040).
	if !w.private.Known && w.d.Hooks.SpareSetPiece != nil {
		req.Look = slices.ContainsFunc(rows, func(r Row) bool { return w.d.Hooks.SpareSetPiece(w.d.World.Inventory.Items[r.Object]) })
	}
	w.StartPrivate(SourceStash, req, now)
}

// atSpot reports whether the bot farms a spot it reached: held or beside, and arrived.
func (w *Warehouse) atSpot() bool {
	f := w.d.Spots.Farm()
	return (f.Held || f.Beside) && f.Arrived
}
