package spots

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestReplayEscortPrice is the replay of the price of a death at a spot with escorts (#1572,
// deathsAtRatioOneEscorted): the pick of TestReplayThinSpots, without the price and with it, over
// BOT_THIN_PER_HALF (1500) solo stays of each brain. It logs, for all picks and for the moved ones
// apart, the moves between spots with and without escorts, the paths of the pick by the bot's level,
// and what the run says of the picked spots. Predicted deaths an hour are those of the run's solo
// stays by die/kill bucket, spots with escorts apart from the others, so a move between the two
// counts. The model's worth net of deaths is priced with the escorts in both rows: one yardstick.
// It takes the environment of TestReplayThinSpots and logs aggregates only.
func TestReplayEscortPrice(t *testing.T) {
	xml, run := os.Getenv("BOT_DATAPACK_XML"), os.Getenv("BOT_THIN_RUN")
	if xml == "" || run == "" {
		t.Skip("BOT_DATAPACK_XML or BOT_THIN_RUN not set")
	}
	perHalf := 1500
	if n, err := strconv.Atoi(os.Getenv("BOT_THIN_PER_HALF")); err == nil && n > 0 {
		perHalf = n
	}
	dp, err := datapack.Load(xml)
	if err != nil {
		t.Fatal(err)
	}
	tm := botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	spots := dp.Spots()
	reg := botclient.NewSpotRegistry(spots, 1)
	escorted := make(map[string]bool, len(spots))
	for i := range spots {
		escorted[spots[i].Maker] = len(spots[i].Minions) > 0
	}
	stays := readStays(t, filepath.Join(run, "outcomes.jsonl"))
	var with, plain []stay
	for _, s := range stays {
		if escorted[s.Spot] {
			with = append(with, s)
		} else {
			plain = append(plain, s)
		}
	}
	deaths := map[bool]*ratioBuckets{true: newRatioBuckets(with), false: newRatioBuckets(plain)}
	t.Logf("run: %d solo stays, %d at spots with escorts; deaths an hour by die/kill, escorts: %s", len(stays), len(with), deaths[true])
	t.Logf("deaths an hour by die/kill, no escorts: %s", deaths[false])
	real := newRealized(stays)
	wants := readWants(t, filepath.Join(run, "demand-final.json"))

	live := botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000}
	// The home runs' bots are told currency 1 (the panel's saved value).
	bot := botclient.DropRates{Item: 100, Spoil: 1, Currency: 1}
	settings := []struct {
		name   string
		rate   botclient.DropRates
		demand bool
	}{
		{"plain, currency 1", bot, false},
		{"demand, currency 1", bot, true},
		{"plain, currency 1000", live, false},
		{"demand, currency 1000", live, true},
	}
	prices := [2]payPrice{defaultPrice, defaultPrice}
	prices[0].escorted = 0
	res := make([]escortTally, len(settings))
	for _, b := range append(sample(stays, "present", perHalf), sample(stays, "new", perHalf)...) {
		s, cfg, _, held := replayBot(b, tm, reg)
		opened := s.openFights(t0)
		for si, st := range settings {
			reg.SetDropRates(st.rate)
			cfg.Persona.DemandNearLevel = true
			held.wants = nil
			if st.demand {
				held.wants = wants
			}
			var picks [2]escortPick
			for k, price := range prices {
				s.price = price
				i, path, _ := replayPick(s, spots, b, t0, false, demandKills)
				p := escortPick{i: i, path: path}
				if path != "none" {
					sp := &spots[i]
					p.escorts = len(sp.Minions) > 0
					if _, kill, die, ok := s.packOdds(sp, t0); ok {
						p.ratio = die / kill
						p.predicted = deaths[p.escorts].perHour(p.ratio)
						p.exp = killExp(sp) * replayRateXP * killsAnHour(kill, defaultKillGap)
					}
					if _, worth, ok := s.earnRate(sp, st.rate, defaultKillGap); ok {
						_, kill, die, _ := s.packOdds(sp, t0)
						p.worth, p.net = worth, worth*defaultPrice.shareOn(sp, true, kill, die)
					}
					p.hours, p.realAdena, p.realExp, p.realDeaths = real.at(sp.Maker, b.Level)
				}
				picks[k] = p
			}
			res[si].add(b, picks)
		}
		s.price = defaultPrice
		s.closeFights(opened)
	}
	reg.SetDropRates(botclient.DefaultDropRates())
	for si, st := range settings {
		t.Logf("%s:\n%s", st.name, res[si].String())
	}
}

// escortPick is one pick of TestReplayEscortPrice and what is known of its spot.
type escortPick struct {
	i                                     int
	path                                  string
	escorts                               bool
	ratio, predicted, worth, net, exp     float64
	hours, realAdena, realExp, realDeaths float64
}

// escortSum is the sum of picks.
type escortSum struct {
	n, escorts, seen                      int
	predicted, worth, net, exp            float64
	hours, realAdena, realExp, realDeaths float64
}

func (s *escortSum) add(p escortPick) {
	if p.path == "none" {
		return
	}
	s.n++
	if p.escorts {
		s.escorts++
	}
	s.predicted += p.predicted
	s.worth += p.worth
	s.net += p.net
	s.exp += p.exp
	if p.hours > 0 {
		s.seen++
		s.hours += p.hours
		s.realAdena += p.realAdena
		s.realExp += p.realExp
		s.realDeaths += p.realDeaths
	}
}

func (s *escortSum) String() string {
	n, h := float64(max(s.n, 1)), max(s.hours, 1e-9)
	return fmt.Sprintf("%d picks, %d with escorts; predicted deaths an hour %.3f; model adena an hour %.3fM, net of deaths %.3fM, exp %.3fM; the run's stays at the spots (%d picks): %.3fM adena, %.3fM exp, %.3f deaths an hour",
		s.n, s.escorts, s.predicted/n, s.worth/n/1e6, s.net/n/1e6, s.exp/n/1e6, s.seen, s.realAdena/h/1e6, s.realExp/h/1e6, s.realDeaths/h)
}

// escortTally is the picks of one setting without (0) and with (1) the price of escorts.
type escortTally struct {
	all, moved [2]escortSum
	// moves counts the moved picks by their old and new spot, paths the picks by level band and path.
	moves map[string]int
	paths [2]map[string]int
}

func (r *escortTally) add(b stay, picks [2]escortPick) {
	if r.moves == nil {
		r.moves = make(map[string]int)
		r.paths = [2]map[string]int{{}, {}}
	}
	moved := picks[0].path != picks[1].path || picks[0].i != picks[1].i
	kind := func(p escortPick) string {
		switch {
		case p.path == "none":
			return "none"
		case p.escorts:
			return "escorts"
		}
		return "no escorts"
	}
	for k, p := range picks {
		r.all[k].add(p)
		r.paths[k][fmt.Sprintf("%02d-%02d %s", b.Level/10*10, b.Level/10*10+9, p.path)]++
		if moved {
			r.moved[k].add(p)
		}
	}
	if moved {
		r.moves[kind(picks[0])+" -> "+kind(picks[1])]++
	}
}

func (r *escortTally) String() string {
	var sb strings.Builder
	for k, name := range []string{"without", "with"} {
		fmt.Fprintf(&sb, "  all, %-7s: %s\n", name, r.all[k].String())
	}
	for k, name := range []string{"without", "with"} {
		fmt.Fprintf(&sb, "  moved, %-7s: %s\n", name, r.moved[k].String())
	}
	fmt.Fprintf(&sb, "  moves: %v\n", r.moves)
	keys := slices.Sorted(maps.Keys(r.paths[0]))
	for k := range r.paths[1] {
		if _, ok := r.paths[0][k]; !ok {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	sb.WriteString("  picks by level and path, without/with:")
	for _, k := range keys {
		fmt.Fprintf(&sb, " %s %d/%d;", k, r.paths[0][k], r.paths[1][k])
	}
	return sb.String()
}
