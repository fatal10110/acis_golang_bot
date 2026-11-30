package botregistry

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

const (
	// DefaultOutAlarm is Config.OutAlarm's default: past it with bots
	// marked online and none in the world, the swarm is out (#847).
	DefaultOutAlarm = 10 * time.Minute
	// WatchTick is how often the supervisor looks for a bot in the world.
	WatchTick = time.Minute
	// outReasonsLogged bounds the end reasons the OutAlarm Error names.
	outReasonsLogged = 5
)

// OutReason is a group of bots marked online with no run playing: their run
// state (halted, cooling down, or none) and the reason their last run
// ended (Bot.StopReason).
type OutReason struct {
	Run    RunState `json:"run"`
	Reason string   `json:"reason"`
	Bots   int      `json:"bots"`
}

// Out groups the bots of l marked online whose run does not play (not
// running and not stopping) by run state and end reason, the largest group
// first.
func Out(l []Status) []OutReason {
	var out []OutReason
	for _, s := range l {
		if !s.Online || s.Run == RunActive || s.Run == RunStopping {
			continue
		}
		reason := cmp.Or(s.StopReason, "no run")
		i := slices.IndexFunc(out, func(o OutReason) bool { return o.Run == s.Run && o.Reason == reason })
		if i < 0 {
			out = append(out, OutReason{Run: s.Run, Reason: reason})
			i = len(out) - 1
		}
		out[i].Bots++
	}
	slices.SortStableFunc(out, func(a, b OutReason) int {
		return cmp.Or(b.Bots-a.Bots, cmp.Compare(a.Run, b.Run), cmp.Compare(a.Reason, b.Reason))
	})
	return out
}

// watchWorld runs every WatchTick. While a bot is in the world, or none is
// marked online, it notes the time; once bots marked online had none in
// the world for OutAlarm, it logs one Error naming how many are out and
// why, and logs again only after a bot is back in the world. It changes no
// run: the breaker and the cool-down decide when a bot logs in again.
func (s *Supervisor) watchWorld() {
	now := s.cfg.Clock.Now()
	running, inWorld := s.inWorld()
	online := s.online()
	if inWorld > 0 || online == 0 {
		if s.outAlarmed && inWorld > 0 {
			s.log.Info("a bot is back in the world", "after", now.Sub(s.inWorldAt).Round(time.Second), "in_world", inWorld)
		}
		s.inWorldAt, s.outAlarmed = now, false
		return
	}
	if s.outAlarmed || now.Sub(s.inWorldAt) < s.cfg.OutAlarm {
		return
	}
	s.outAlarmed = true
	l := make([]Status, 0, len(s.cfg.Registry.Bots()))
	for _, b := range s.cfg.Registry.Bots() {
		l = append(l, Status{Bot: b, Run: s.runs[b.Account].state()})
	}
	out := Out(l)
	n := 0
	for _, o := range out {
		n += o.Bots
	}
	args := []any{"for", now.Sub(s.inWorldAt).Round(time.Second), "online", online, "running", running, "out", n, "reasons", outSummary(out)}
	if err := s.cfg.Gate.Err(); err != nil {
		args = append(args, "breaker", err)
	}
	s.log.Error("no bot in the world", args...)
}

// inWorld counts the live runs and those whose bot plays in the world.
func (s *Supervisor) inWorld() (running, inWorld int) {
	for _, st := range s.runs {
		if st.cancel == nil {
			continue
		}
		running++
		if st.bot != nil && st.bot.Status().State == botclient.StateOnline {
			inWorld++
		}
	}
	return running, inWorld
}

// outSummary names the largest groups of out, outReasonsLogged at most.
func outSummary(out []OutReason) string {
	var b strings.Builder
	for i, o := range out {
		if i == outReasonsLogged {
			fmt.Fprintf(&b, "; and %d more", len(out)-i)
			break
		}
		if i > 0 {
			b.WriteString("; ")
		}
		fmt.Fprintf(&b, "%d %s: %s", o.Bots, o.Run, o.Reason)
	}
	return b.String()
}
