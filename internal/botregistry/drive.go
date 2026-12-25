package botregistry

import (
	"cmp"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The recipe drive's organizer side (#1552, docs/recipe-drive.md): from the travel map, the spot
// registry, the market board and the scrolls the bots hold, each pass, the recipes the drive may hunt
// with their sources (botparty.DriveRecipe), and the board it publishes for the workshops and the
// bots (botclient.DriveBoard). The organizer's goroutine owns the state; the board is the registry's.

const (
	// DriveLevel is the Create Item level of the recipes of the drive: the level every workshop of the
	// run reaches, whose armor recipes the epic #1548 asks the bots to earn.
	DriveLevel = 4
	// driveWatchSources is how many sources of each recipe still short the bots report their kill
	// times against (Watch): the likeliest first.
	driveWatchSources = 3
)

// driveCatalog is a recipe of the drive as the travel map and the spots give it, as long as the drop
// rates and the spots stand: its sources, the likeliest first, each at the server's rates.
type driveCatalog struct {
	scroll, recipe, level int32
	worth                 int64
	sources               []botparty.DriveSource
}

// driveState is the drive's state of the organizer: the catalog it built for the rates it was built
// at, and the board it published last. Its goroutine (the Organizer's or the Supervisor's) owns it.
type driveState struct {
	travel  *botclient.TravelMap
	rates   botclient.DropRates
	catalog []driveCatalog
	// view is the last board snapshot read, version its version.
	view      botclient.MarketView
	published *botclient.DriveBoard
}

// read are the recipes of the drive this pass, in the order the planner tries them, and the board
// they publish at now: nil, with the board withdrawn, with the drive off (Drive.Bots 0) or no source of
// the facts (the store registry, the spot registry, the travel map). A recipe is left out when two
// workshops know it, or no workshop of the board could ask for it.
func (d *driveState) read(src DemandSource, p botparty.Drive, now time.Time) []botparty.DriveRecipe {
	if p.Bots <= 0 || src.Stores == nil || src.Spots == nil || src.Travel == nil {
		d.withdraw(src)
		return nil
	}
	if d.travel != src.Travel || d.rates != src.Spots.DropRates() || d.catalog == nil {
		d.travel, d.rates = src.Travel, src.Spots.DropRates()
		d.catalog = buildDriveCatalog(src.Travel, src.Spots.Spots(), d.rates)
	}
	if v, ok := src.Stores.Snapshot(d.view.Version(), now); ok {
		d.view = v
	}
	roster := d.view.Roster()
	held := src.Stores.HeldScrolls(now)
	found := d.view.HuntTotals()
	var out []botparty.DriveRecipe
	var asks []botclient.DriveAsk
	for _, c := range d.catalog {
		knowers := 0
		for _, e := range roster {
			if slices.Contains(e.Book(), c.recipe) {
				knowers++
			}
		}
		asking := botparty.DriveKnowers - knowers
		// Nobody asks for it: no workshop that reads the board lacks it at a level that crafts it. The
		// knowers count both brains (a known recipe is crafted whichever brain plays the workshop, and
		// a scroll sale sells to either); only a workshop of the new brain asks.
		if asking <= 0 || !slices.ContainsFunc(roster, func(e botclient.RosterEntry) bool {
			return e.ReadsDrive() && e.CreateItem() >= c.level && !slices.Contains(e.Book(), c.recipe)
		}) {
			continue
		}
		asks = append(asks, botclient.DriveAsk{Scroll: c.scroll, Recipe: c.recipe, Level: c.level, Workshops: asking, Worth: c.worth})
		// A scroll held and one found are the same scroll once it reaches a workshop.
		tot := found[c.scroll]
		covered := max(held[c.scroll], len(tot.Found()))
		out = append(out, botparty.DriveRecipe{Scroll: c.scroll, Recipe: c.recipe, Knowers: knowers, Covered: covered, Sources: c.sources})
	}
	d.publish(src, &botclient.DriveBoard{Asks: asks, Watch: driveWatch(out)})
	return out
}

// publish sets the registry's board to b, only when it differs from the last published one.
func (d *driveState) publish(src DemandSource, b *botclient.DriveBoard) {
	if d.published != nil && slices.Equal(d.published.Asks, b.Asks) && slices.Equal(d.published.Watch, b.Watch) {
		return
	}
	d.published = b
	src.Stores.SetDrive(b)
}

// withdraw takes the published board back.
func (d *driveState) withdraw(src DemandSource) {
	if d.published == nil {
		return
	}
	d.published = nil
	if src.Stores != nil {
		src.Stores.SetDrive(nil)
	}
}

// driveWatch are the monsters the bots report kill times against: the best sources of every recipe
// still short of scrolls (need above 0). A covered recipe holds no place, and a recipe no group can
// hunt holds none from the others: each is weighed every pass.
func driveWatch(rs []botparty.DriveRecipe) []int32 {
	var out []int32
	for i := range rs {
		if rs[i].Need() <= 0 {
			continue
		}
		for _, s := range rs[i].Sources[:min(len(rs[i].Sources), driveWatchSources)] {
			out = append(out, s.NPC)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// buildDriveCatalog lists the recipes of the drive: the recipes of craft level DriveLevel (Dwarven or
// common: the chain mail shirt's is Dwarven, and a workshop's roster level is its craft level) whose product is armor a bot may wear, with a scroll some monster of a spot drops
// or spoils, highest product price first. Each source is at the server's rates, and its spots are
// those holding the monster.
func buildDriveCatalog(t *botclient.TravelMap, spots []datapack.Spot, rates botclient.DropRates) []driveCatalog {
	var out []driveCatalog
	for _, r := range t.Recipes() {
		gear, ok := t.Gear()[r.Product.ItemID]
		if r.Level != DriveLevel || r.ScrollID == 0 || !ok || !armorPiece(gear.Tmpl()) {
			continue
		}
		c := driveCatalog{scroll: r.ScrollID, recipe: r.ID, level: r.Level, worth: int64(t.Prices()[r.Product.ItemID]) * int64(r.Product.Count)}
		for _, s := range botclient.RatedScrollSources(t.ScrollSources()[r.ScrollID], rates) {
			if s.Chance <= 0 {
				continue
			}
			ds := botparty.DriveSource{NPC: s.NPC, Level: int32(s.Level), Spoil: s.Spoil, Finds: s.Chance / 100, Spots: driveSpots(spots, s.NPC)}
			if len(ds.Spots) > 0 {
				c.sources = append(c.sources, ds)
			}
		}
		if len(c.sources) > 0 {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b driveCatalog) int {
		return cmp.Or(cmp.Compare(b.worth, a.worth), cmp.Compare(a.scroll, b.scroll))
	})
	return out
}

// armorParts are the body parts of the armor the drive hunts for: the body, the legs, the head, the
// hands, the feet and the shield, not the jewelry (the epic #1548's list).
var armorParts = []string{"chest", "fullarmor", "legs", "head", "gloves", "feet", "lhand"}

// armorPiece reports whether it is a piece of armor in the sense of armorParts.
func armorPiece(it datapack.Item) bool {
	return it.Type == "Armor" && slices.Contains(armorParts, it.BodyPart)
}

// driveSpots are the spots holding npc as a demand order has them (botclient orderSpots): its share
// of each spot's spawns, the spot's event and the point a leader claims it by.
func driveSpots(spots []datapack.Spot, npc int32) []botparty.OrderSpot {
	var out []botparty.OrderSpot
	for i := range spots {
		sp := &spots[i]
		var n, c float64
		for _, mob := range sp.Monsters {
			n += float64(mob.Count)
			if mob.NPCID == npc {
				c += float64(mob.Count)
			}
		}
		if c == 0 {
			continue
		}
		out = append(out, botparty.OrderSpot{
			Spot: sp.Maker, Share: c / n, Event: sp.Event,
			Center: botparty.Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z},
		})
	}
	return out
}
