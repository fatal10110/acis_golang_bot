package market

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// scanDriveKills is driveKills as it found a monster's spots before the index: by reading every
// spot's monsters.
func scanDriveKills(m *Market, out []botclient.OrderKill, all []datapack.Spot, open []bool, now time.Time) []botclient.OrderKill {
	here, onNav := m.locate(now)
	for _, npc := range m.drive().Watch {
		var holds []botclient.OrderSpot
		for i := range all {
			if open[i] && slices.ContainsFunc(all[i].Monsters, func(mob datapack.Mob) bool { return mob.NPCID == npc }) {
				holds = append(holds, botclient.OrderSpot{Spot: i})
			}
		}
		if len(holds) == 0 {
			continue
		}
		var makers []string
		if onNav {
			for _, o := range holds {
				if w := m.walkSpots(here, []botclient.OrderSpot{o}, map[int]bool{}); len(w) == 1 && m.d.Spots.DemandReadFits(&all[o.Spot], now) {
					makers = append(makers, w[0])
				}
			}
		}
		if j := slices.IndexFunc(out, func(k botclient.OrderKill) bool { return k.NPC == npc }); j >= 0 {
			out[j].Spots = slices.DeleteFunc(out[j].Spots, func(maker string) bool { return !slices.Contains(makers, maker) })
			continue
		}
		one := datapack.Spot{Monsters: slices.DeleteFunc(slices.Clone(all[holds[0].Spot].Monsters), func(mob datapack.Mob) bool { return mob.NPCID != npc })}
		t, ok := m.d.Spots.KillTime(&one)
		if !ok {
			continue
		}
		out = append(out, botclient.OrderKill{NPC: npc, Seconds: t, Spots: makers})
	}
	return out
}

// TestDriveKillsAsScan (#1733): over random spots, watch lists and open spots, driveKills answers
// as it did when it read every spot for each watched monster.
func TestDriveKillsAsScan(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	npc := func() int32 { return partyNPC + rng.Int32N(5) }
	var kills, makers, deleted int
	for range 60 {
		var list []datapack.Spot
		for i := range 2 + rng.IntN(10) {
			// Near, past the navigation's wall or out of reach.
			x := []int32{1000, 3000, 4500, eastX, farX}[rng.IntN(5)]
			sp := spotOf(string(rune('a'+i)), x, 22, 24, 9)
			for range rng.IntN(4) {
				sp.Monsters = append(sp.Monsters, datapack.Mob{NPCID: npc(), Level: 22, Count: 1 + rng.IntN(3), Combat: datapack.Combat{HP: float64(200 + rng.IntN(400)), PDef: 80, MDef: 50}})
			}
			list = append(list, sp)
		}
		r, _, _ := leaderRig(t, "a", list...)
		// A bot the fight model can judge: strong enough for some of the monsters.
		r.m.d.Spots = spots.New(spots.Deps{
			World: r.w, Persona: r.p, Cfg: r.cfg, Walker: r.m.d.Walker,
			Build: func() facts.Build { return facts.Build{} },
			Hooks: spots.Hooks{Profile: func() charmodel.Profile {
				return charmodel.Profile{MaxHP: 1500, PAtk: 200, PAtkSpd: 400, Accuracy: 60, Evasion: 50, PDef: 250}
			}},
		})
		board := &botclient.DriveBoard{}
		for range 1 + rng.IntN(5) {
			board.Watch = append(board.Watch, npc())
		}
		reg := botclient.NewStoreRegistry([]Point{{}}, r.tm, 5, 150)
		r.cfg.Market = reg
		reg.SetDrive(board)
		open := make([]bool, len(list))
		for i := range open {
			open[i] = rng.IntN(4) > 0
		}
		// Some monsters have their kill time already, with spots to lose.
		var top []botclient.OrderKill
		if rng.IntN(2) == 0 {
			top = append(top, botclient.OrderKill{NPC: board.Watch[0], Seconds: 5, Spots: []string{"a", "b", "c", "d"}})
		}
		clone := func() []botclient.OrderKill {
			out := slices.Clone(top)
			for i := range out {
				out[i].Spots = slices.Clone(out[i].Spots)
			}
			return out
		}
		want := scanDriveKills(r.m, clone(), r.cfg.Spots.Spots(), open, t0)
		got := r.m.driveKills(clone(), r.cfg.Spots.Spots(), open, map[int]bool{}, t0)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("watch %v, open %v over %+v:\n got %+v\nwant %+v", board.Watch, open, list, got, want)
		}
		for i, k := range got {
			if i < len(top) {
				if len(k.Spots) > 0 && len(k.Spots) < 4 {
					deleted++
				}
				continue
			}
			kills++
			makers += len(k.Spots)
		}
	}
	if kills < 20 || makers < 20 || deleted == 0 {
		t.Fatalf("%d kill times, %d makers, %d top orders that lost some spots: too little to compare", kills, makers, deleted)
	}
}
