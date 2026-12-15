package botclient

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestNeighborSizingShipped sizes the neighbors of a spot against the
// shipped datapack (#1110): for every class row, at the start and the end
// level of its band, with the budget's reference gear (budgetCharacter), it
// counts the spots that fit its level, those among them whose fight it
// passes by its margin with the spot's own monsters, and those it passes no
// longer once the neighbors join them. It logs one line per row and the
// total per band; it skips without BOT_DATAPACK_XML and asserts nothing.
func TestNeighborSizingShipped(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	d := loadBudgetData(t, dir)
	type band struct{ rows, fit, own, lost, addLost, emptied int }
	bands := map[string]*band{}
	var names []string
	policy := defaultSpotPolicy()
	for _, end := range []bool{false, true} {
		ids := make([]int32, 0, len(d.travel.classes))
		for id := range d.travel.classes {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		for _, id := range ids {
			start, last, ok := rowSpan(id)
			if !ok || start == 40 && !slices.Contains(secondRows(), id) {
				continue
			}
			level := start
			if end {
				level = last
			}
			for _, r := range budgetBuilds(d.travel.classes, id, level) {
				c := d.budgetCharacter(t, r, false)
				b := c.brain
				margin := b.spotMargin(&r.bd)
				attack, _, priced := b.spotAttack(&r.bd)
				if margin <= 0 || !priced {
					continue
				}
				var servitor *charmodel.Profile
				if sv, ok := b.servitorModel(); ok {
					servitor = &sv
				}
				// how is none (the spot's own monsters), mean (the neighbors
				// among the threats, as shipped) or added (each neighbor
				// one more attacker beside the threat, as the minions are:
				// not shipped, sized for comparison).
				passes := func(s *datapack.Spot, how string) bool {
					in := charmodel.FightInput{
						Self: c.self, Step: attack, Targets: s.Mobs, Threats: s.Mobs, Minions: s.Minions,
						Margin: margin, Fights: spotPack(s), Servitor: servitor,
					}
					switch how {
					case "none":
						in.Fights -= s.NeighborCount()
					case "mean":
						in.Neighbors = s.Neighbors
					case "added":
						own := 0
						for _, m := range s.Mobs {
							own += m.Count
						}
						in.Minions = slices.Clone(in.Minions)
						for _, n := range s.Neighbors {
							in.Minions = append(in.Minions, datapack.Mob{NPCID: n.NPCID, Level: n.Level, Combat: *n.Combat, Count: int(math.Round(n.Count * float64(own)))})
						}
					}
					f, ok := charmodel.PackFight(in)
					return !ok || f.Die >= margin*f.Kill
				}
				var fit, own, lost, addLost int
				for i := range d.spots {
					s := &d.spots[i]
					if s.Event != "" || !policy.fits(s, int(level)) {
						continue
					}
					fit++
					if !passes(s, "none") {
						continue
					}
					own++
					if !passes(s, "mean") {
						lost++
					}
					if !passes(s, "added") {
						addLost++
					}
				}
				name := fmt.Sprintf("%d-%d", start, last)
				bd := bands[name]
				if bd == nil {
					bd = &band{}
					bands[name] = bd
					names = append(names, name)
				}
				bd.rows++
				bd.fit, bd.own, bd.lost, bd.addLost = bd.fit+fit, bd.own+own, bd.lost+lost, bd.addLost+addLost
				if own > 0 && own == lost {
					bd.emptied++
				}
				t.Logf("band %s level %d %s: %d spots fit the level, %d pass on their own monsters, %d stop passing with neighbors (%d if each were one more attacker)", name, level, r.name, fit, own, lost, addLost)
			}
		}
	}
	var sum strings.Builder
	for _, n := range names {
		b := bands[n]
		fmt.Fprintf(&sum, "band %s: %d rows, passing spots %d -> %d (%.1f %% lost), rows left with none %d; as one more attacker each: -> %d (%.1f %% lost)\n",
			n, b.rows, b.own, b.own-b.lost, 100*float64(b.lost)/float64(max(1, b.own)), b.emptied, b.own-b.addLost, 100*float64(b.addLost)/float64(max(1, b.own)))
	}
	t.Log("\n" + sum.String())
}
