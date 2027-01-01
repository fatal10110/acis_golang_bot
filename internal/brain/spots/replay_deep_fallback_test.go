package spots_test

import (
	"cmp"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// episodeGap parts two episodes of a leader's "no spot of its band" lines: the line repeats each
// retry while the episode lasts.
const episodeGap = 5 * time.Minute

// episodes are the run's fallback claims, one for each episode of a leader's "no spot of its band in
// reach, no trip" lines, each picked again from where the leader was.
func (e *nearEnv) episodes(x *deepRun) []*nearClaim {
	e.towns = x.towns
	class := map[string]int32{}
	for _, b := range x.bots {
		class[b.account] = b.class
	}
	role, margin := map[string]string{}, map[string]float64{}
	for _, s := range x.stays {
		if s.account != "" {
			role[s.account], margin[s.account] = s.Role, s.Margin
		}
	}
	var out []*nearClaim
	for name, d := range x.deep {
		a := x.accounts[name]
		var last time.Time
		for _, l := range d.noSpot {
			again := l.at.Sub(last) <= episodeGap
			last = l.at
			if again || a == nil || margin[name] == 0 {
				continue
			}
			level, ok := a.levelNear(l.at)
			members := x.members(name, l.at)
			if !ok || len(members) == 0 {
				continue
			}
			est := e.track(a, l.at, botclient.Point{})
			if est == (botclient.Point{}) {
				continue
			}
			from, _ := e.place(est, l.at, d.linesNear(l.at, lineSpan))
			out = append(out, &nearClaim{
				key: claimKey{name, l.at}, level: level, class: class[name], role: role[name], margin: margin[name],
				members: members, from: from,
			})
		}
	}
	slices.SortFunc(out, func(a, b *nearClaim) int {
		return cmp.Or(a.key.at.Compare(b.key.at), cmp.Compare(a.key.account, b.key.account))
	})
	return out
}

// lowerOnly is change applied to a pick's orders whose candidates are all lowGap or more under level:
// the fallback's (claimPartyLower). A wide band's first order is its band pick's and is left as it
// is; a narrow band's pick never asks the exp an hour, so its first order is the fallback's.
func (e *nearEnv) lowerOnly(level int32, wide bool, change func([]spots.Cand, map[int]float64)) func([]spots.Cand, map[int]float64) {
	calls := 0
	return func(cands []spots.Cand, exp map[int]float64) {
		calls++
		if wide && calls == 1 || slices.ContainsFunc(cands, func(c spots.Cand) bool { return int(level)-e.tops[e.list[c.I].Maker] < lowGap }) {
			return
		}
		change(cands, exp)
	}
}

// TestReplayPartyDeepFallback is the order of a party's lower fallback (#1373): each episode of a
// leader with no spot of its band and no trip is picked again as it is (the control) and with the
// fallback's candidates ranked without the MaxTravel part, or by the exp an hour with the time
// between kills, judged as TestReplayPartyDeep judges, each pick as a stay of the run's middle
// claim. It skips as TestReplayPartyNear does.
func TestReplayPartyDeepFallback(t *testing.T) {
	xmlDir, runs := os.Getenv("BOT_DATAPACK_XML"), os.Getenv("BOT_THIN_RUN")
	files := botclient.NavFiles{
		Geodata: os.Getenv("BOT_NAV_GEODATA"), Geoengine: os.Getenv("BOT_NAV_GEOENGINE"),
		Cache: os.Getenv("BOT_NAV_GEODATA_CACHE"), NavCache: os.Getenv("BOT_NAV_CACHE"), LRUBytes: nav.DefaultMemberCacheBytes,
	}
	if xmlDir == "" || runs == "" || files.Geodata == "" || files.Geoengine == "" || files.Cache == "" || files.NavCache == "" {
		t.Skip("BOT_DATAPACK_XML, BOT_THIN_RUN or BOT_NAV_* not set")
	}
	e := newNearEnv(t, xmlDir, files)
	var read []*deepRun
	var records []pstay
	for _, dir := range strings.Split(runs, ",") {
		x := readDeepRun(t, dir)
		read = append(read, x)
		for _, s := range x.stays {
			if s.account != "" {
				records = append(records, s)
			}
		}
	}
	for _, x := range read {
		claims, _ := e.claims(x)
		var hours []float64
		for _, c := range claims {
			hours = append(hours, c.hours())
		}
		slices.Sort(hours)
		stay, speed := at(hours, .5), x.walks.speed()
		all := e.episodes(x)
		var judged []*deepClaim
		var picks [][]deepPick
		var none int
		// By narrow and wide band.
		var tried, fallback [2]int
		var changed [2][2]int
		// At most about 250 episodes of a run, evenly through it.
		step := max(len(all)/250, 1)
		for i := 0; i < len(all); i += step {
			c := &deepClaim{nearClaim: all[i], run: x}
			c.stays = []pstay{{Minutes: stay * 60}}
			lo, hi := c.level, c.level
			for _, m := range c.members {
				lo, hi = min(lo, m.level), max(hi, m.level)
			}
			policy := botclient.DefaultPersona().Spots
			wide, band := policy.WideBand(int(lo), int(hi)), 0
			if wide {
				band = 1
			}
			tried[band]++
			reg, out := e.registry(nil), heldSpots(x.stays, c.key.at, c.key.account)
			base := e.pickDeep(c, reg, orderArm{}, out)
			if base.spot == "" {
				none++
				continue
			}
			if int(c.level)-e.tops[base.spot] < lowGap {
				continue
			}
			fallback[band]++
			row := []deepPick{base}
			for k, change := range []func([]spots.Cand, map[int]float64){oneReach, e.killGap(betweenKills)} {
				got := e.pickDeep(c, reg, orderArm{change: e.lowerOnly(c.level, wide, change)}, out)
				if got.spot != base.spot {
					changed[k][band]++
				}
				row = append(row, got)
			}
			judged, picks = append(judged, c), append(picks, row)
		}
		t.Logf("%s: %d episodes, every %d picked again (narrow band %d, wide %d): none %d, a spot %d or more under %d narrow and %d wide, of them changed by one reach %d and %d, by kill gap %d and %d",
			x.name, len(all), step, tried[0], tried[1], none, lowGap, fallback[0], fallback[1], changed[0][0], changed[0][1], changed[1][0], changed[1][1])
		if len(judged) > 0 {
			for k, name := range []string{"one reach", "kill gap"} {
				e.judge(x, judged, picks, k+1, name, "lower fallback", func(*deepClaim) bool { return true }, records, speed)
			}
		}
	}
}
