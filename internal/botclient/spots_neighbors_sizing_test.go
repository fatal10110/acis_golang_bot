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

// sizing is the spots a class row passes, counted for a stock of potions.
type sizing struct{ fit, own, lost, addLost, antOwn, antLost int }

func (z *sizing) add(o sizing) {
	z.fit, z.own, z.lost, z.addLost, z.antOwn, z.antLost = z.fit+o.fit, z.own+o.own, z.lost+o.lost, z.addLost+o.addLost, z.antOwn+o.antOwn, z.antLost+o.antLost
}

// TestNeighborSizingShipped sizes the neighbors of a spot against the
// shipped datapack (#1110): for every class row, at the start and the end
// level of its band, with the budget's reference gear (budgetCharacter), it
// counts the spots that fit its level, those among them whose fight it
// passes by its margin with the spot's own monsters, and those it passes no
// longer once the neighbors join them, with no potion and with a stock that
// restores twice its HP (the neighbors count in the fights the potions are
// shared over). It logs one line per row and the total per band, and reads
// the Ant Nest (gludio05_1923*) apart; it skips without BOT_DATAPACK_XML and
// asserts nothing.
func TestNeighborSizingShipped(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	d := loadBudgetData(t, dir)
	type band struct {
		rows            int
		bare, potions   sizing
		bareEmptied, pe int
	}
	bands := map[string]*band{}
	var names []string
	policy := defaultSpotPolicy()
	ant, antNeighbors := 0, 0.0
	for i := range d.spots {
		if strings.HasPrefix(d.spots[i].Maker, "gludio05_1923") {
			ant++
			antNeighbors += d.spots[i].NeighborCount()
		}
	}
	t.Logf("Ant Nest: %d spots, %.1f neighbors a spot on average", ant, antNeighbors/float64(max(1, ant)))
	ids := make([]int32, 0, len(d.travel.classes))
	for id := range d.travel.classes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, end := range []bool{false, true} {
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
				passes := func(s *datapack.Spot, how string, potions bool) bool {
					in := charmodel.FightInput{
						Self: c.self, Step: attack, Targets: s.Mobs, Threats: s.Mobs, Minions: s.Minions,
						Margin: margin, Fights: spotPack(s), Servitor: servitor,
					}
					if potions {
						in.PotionHP, in.PotionRate = 2*c.self.MaxHP, c.self.MaxHP/10
					}
					switch how {
					case "none":
						in.Fights -= s.NeighborCount()
					case "mean":
						in.Neighbors, in.OwnShare = s.Neighbors, s.OwnShare()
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
				var z [2]sizing
				for i := range d.spots {
					s := &d.spots[i]
					if s.Event != "" || !policy.Fits(s, int(level)) {
						continue
					}
					isAnt := strings.HasPrefix(s.Maker, "gludio05_1923")
					for k, potions := range []bool{false, true} {
						z[k].fit++
						if !passes(s, "none", potions) {
							continue
						}
						z[k].own++
						if isAnt {
							z[k].antOwn++
						}
						if !passes(s, "mean", potions) {
							z[k].lost++
							if isAnt {
								z[k].antLost++
							}
						}
						if !passes(s, "added", potions) {
							z[k].addLost++
						}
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
				bd.bare.add(z[0])
				bd.potions.add(z[1])
				if z[0].own > 0 && z[0].own == z[0].lost {
					bd.bareEmptied++
				}
				if z[1].own > 0 && z[1].own == z[1].lost {
					bd.pe++
				}
				t.Logf("band %s level %d %s: %d spots fit the level; pass on their own monsters, stop passing with neighbors (and if each were one more attacker): no potion %d, %d (%d); potions %d, %d (%d)",
					name, level, r.name, z[0].fit, z[0].own, z[0].lost, z[0].addLost, z[1].own, z[1].lost, z[1].addLost)
			}
		}
	}
	pct := func(a, b int) float64 { return 100 * float64(a) / float64(max(1, b)) }
	var sum strings.Builder
	for _, n := range names {
		b := bands[n]
		for _, k := range []struct {
			name string
			z    sizing
			e    int
		}{{"no potion", b.bare, b.bareEmptied}, {"potions", b.potions, b.pe}} {
			fmt.Fprintf(&sum, "band %s, %s: %d rows, passing spots %d -> %d (%.1f %% lost), rows left with none %d; as one more attacker each: -> %d (%.1f %% lost); Ant Nest passing %d, lost %d\n",
				n, k.name, b.rows, k.z.own, k.z.own-k.z.lost, pct(k.z.lost, k.z.own), k.e, k.z.own-k.z.addLost, pct(k.z.addLost, k.z.own), k.z.antOwn, k.z.antLost)
		}
	}
	t.Log("\n" + sum.String())
}
