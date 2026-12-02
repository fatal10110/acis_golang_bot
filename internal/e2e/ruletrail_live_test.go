package e2e

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// ruleTrailEvery is how often a ruleTrail samples its bot's status: a rule
// held for less may go unseen, which a trail of what held the turn for
// seconds does not miss.
const ruleTrailEvery = 100 * time.Millisecond

// ruleTrailLen is how many rule changes a ruleTrail keeps, the last ones.
const ruleTrailLen = 60

// ruleTrail is the rule trace of a running bot: each change of the rule of
// its latest decision (Status.Rule), with when and where, sampled every
// ruleTrailEvery from traceRules until the test ends. A failed scenario
// logs it: which rule held the turn while the bot did not serve (#950,
// #953).
type ruleTrail struct {
	mu    sync.Mutex
	lines []string // guarded by mu
}

// traceRules starts the rule trace of b; the sampler stops and is joined
// when the test ends, before the bot's own cleanup logs it out.
func traceRules(t *testing.T, b *botclient.Bot) *ruleTrail {
	t.Helper()
	r := &ruleTrail{}
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		tick := time.NewTicker(ruleTrailEvery)
		defer tick.Stop()
		last := "\x00"
		for {
			select {
			case <-done:
				return
			case <-tick.C:
			}
			st := b.Status()
			if st.Rule == last {
				continue
			}
			last = st.Rule
			r.add(fmt.Sprintf("%s %q at %v", st.At.Format("15:04:05.000"), st.Rule, st.Position))
		}
	}()
	t.Cleanup(func() {
		close(done)
		<-stopped
	})
	return r
}

func (r *ruleTrail) add(line string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, line)
	if len(r.lines) > ruleTrailLen {
		r.lines = r.lines[len(r.lines)-ruleTrailLen:]
	}
}

// String is the trace, oldest change first.
func (r *ruleTrail) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.lines, "; ")
}
