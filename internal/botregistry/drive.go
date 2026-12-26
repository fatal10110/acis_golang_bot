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
	// partSettle is how long the board lists a part before a want of it counts: a workshop posts the
	// want once per market.demandGap (a minute), and a want posted before the board listed the part
	// never passed the market's readyParts. Twice the gap is a pass of every workshop that reads the
	// board with the part listed (#1575).
	partSettle = 2 * time.Minute
)

// driveCatalog is a recipe of the drive as the travel map and the spots give it, as long as the drop
// rates and the spots stand: its sources, the likeliest first, each at the server's rates.
type driveCatalog struct {
	scroll, recipe, level int32
	worth                 int64
	sources               []botparty.DriveSource
	// part is the item of the recipe's own part (its first material, no merchant sells it and no
	// recipe makes it), partCount how many a craft takes and partSources the monsters that drop or
	// spoil it, the likeliest first, at the same rates (#1575). 0 and none for a recipe with no part
	// a monster of a spot gives.
	part, partCount int32
	partSources     []botparty.DriveSource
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
	// listed is when each part of the published board was first listed, kept while it stays listed.
	listed map[int32]time.Time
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
	heldParts := src.Stores.HeldParts(now)
	found := d.view.HuntTotals()
	var out, parts []botparty.DriveRecipe
	var asks []botclient.DriveAsk
	var partItems []int32
	listed := make(map[int32]time.Time)
	for _, c := range d.catalog {
		knowers := 0
		var readers []int32
		for _, e := range roster {
			if slices.Contains(e.Book(), c.recipe) {
				knowers++
				if e.ReadsDrive() {
					readers = append(readers, e.Owner())
				}
			}
		}
		if c.part != 0 && len(readers) > 0 && len(c.partSources) > 0 {
			partItems = append(partItems, c.part)
			since, ok := d.listed[c.part]
			if !ok {
				since = now
			}
			listed[c.part] = since
			// A part is hunted when a workshop that reads the board and knows the recipe wants it on
			// the board: only a workshop whose chain the craft step makes with the part posts that
			// want (the market's wantPieces), so the organizer needs to see no chain. The want counts
			// once the board has listed the part for partSettle: an earlier one is the ungated want
			// a workshop posted before it read the board's part.
			// The units asked are the readers' wants of it summed: a workshop wants the parts of
			// up to three pieces net of its own stock (#1587).
			var units int
			for _, w := range d.view.Wants() {
				if w.Item() == c.part && slices.Contains(readers, w.Owner()) {
					units += int(w.Units())
				}
			}
			if units > 0 && now.Sub(since) >= partSettle {
				tot := found[c.part]
				covered := partsCovered(c.part, tot.Found(), heldParts, readers)
				parts = append(parts, botparty.DriveRecipe{Scroll: c.part, Recipe: c.recipe, Knowers: knowers, Units: units, Covered: covered, Part: true, Sources: c.partSources})
			}
		}
		if len(c.sources) == 0 {
			continue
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
	d.listed = listed
	// A part of a known recipe is hunted before a recipe is (docs/recipe-drive.md "Recipe or part").
	out = append(parts, out...)
	slices.Sort(partItems)
	d.publish(src, &botclient.DriveBoard{Asks: asks, Watch: driveWatch(out), Parts: partItems})
	return out
}

// partsCovered are the units of part the drive counts as covered (#1587): the parts the bots carry
// (held, by owner) and the finds on their way (found, the bots with a found claim), the two of one bot
// once: a finder that carries eight parts has a found claim and a report, and covers eight, a finder
// whose report has not come yet covers the one find its claim says. The workshops' own stock is none of
// it: their want is net of it, and a workshop reports no parts (readers are left out).
func partsCovered(part int32, found []int32, held map[int32]map[int32]int32, readers []int32) int {
	units := make(map[int32]int32)
	for owner, h := range held {
		if n := h[part]; n > 0 && !slices.Contains(readers, owner) {
			units[owner] = n
		}
	}
	for _, bot := range found {
		units[bot] = max(units[bot], 1)
	}
	var n int
	for _, u := range units {
		n += int(u)
	}
	return n
}

// publish sets the registry's board to b, only when it differs from the last published one.
func (d *driveState) publish(src DemandSource, b *botclient.DriveBoard) {
	if d.published != nil && slices.Equal(d.published.Asks, b.Asks) && slices.Equal(d.published.Watch, b.Watch) && slices.Equal(d.published.Parts, b.Parts) {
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
	d.published, d.listed = nil, nil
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
	made := make(map[int32]bool)
	for _, r := range t.Recipes() {
		made[r.Product.ItemID] = true
	}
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
		// The recipe's own part is its first material (recipes.xml); a piece with another first
		// material (a merchant's or an intermediate) has no part to hunt.
		if len(r.Materials) > 0 {
			if m := r.Materials[0]; !made[m.ItemID] && !sold(t, m.ItemID) {
				c.part, c.partCount, c.partSources = m.ItemID, m.Count, partSources(t, spots, rates, m.ItemID)
			}
		}
		if len(c.sources) > 0 || len(c.partSources) > 0 {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b driveCatalog) int {
		return cmp.Or(cmp.Compare(b.worth, a.worth), cmp.Compare(a.scroll, b.scroll))
	})
	return out
}

// partSources are the monsters of the spots that drop or spoil item, at rates, the likeliest first
// (the expected count a kill, as ItemDrop.RatedEach rolls it, the lower level on a tie): a drop
// source and a spoil source of one monster are two. Each carries the spots that hold it.
func partSources(t *botclient.TravelMap, spots []datapack.Spot, rates botclient.DropRates, item int32) []botparty.DriveSource {
	var out []botparty.DriveSource
	seen := make(map[int32]bool)
	for i := range spots {
		for _, mob := range spots[i].Monsters {
			if seen[mob.NPCID] {
				continue
			}
			seen[mob.NPCID] = true
			for _, d := range t.Drops()[mob.NPCID] {
				if f := d.RatedEach(rates); d.Item() == item && f > 0 {
					out = append(out, botparty.DriveSource{NPC: mob.NPCID, Level: int32(mob.Level), Spoil: d.Spoil(), Finds: f, Spots: driveSpots(spots, mob.NPCID)})
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b botparty.DriveSource) int {
		return cmp.Or(cmp.Compare(b.Finds, a.Finds), cmp.Compare(a.Level, b.Level), cmp.Compare(a.NPC, b.NPC), cmp.Compare(btoi(a.Spoil), btoi(b.Spoil)))
	})
	return out
}

// sold reports a merchant selling item.
func sold(t *botclient.TravelMap, item int32) bool {
	_, ok := t.Cheapest()[item]
	return ok
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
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
