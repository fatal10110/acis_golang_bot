package brain

import "time"

// The loop's arms, as the late-wakeup line names them.
const (
	armStart   = "start"
	armTimer   = "timer"
	armEvents  = "events"
	armVerdict = "verdict"
	armMail    = "mail"
	armLogout  = "logout"
)

// The steps of the timer arm, as the late-wakeup line names them. A reading of
// the clock at every call and rule would cost most of an ordinary decision
// again, so a step is a group of them, named by its first and last one. The
// calls before the first rule are cut by beforeFirstRule, the play table by
// rowSteps; these are the other ones.
const (
	stepEvents = "events" // the events queued meanwhile, applied before the wake
	stepSend   = "send"   // a frame's write
	stepStore  = "rows store"
	// stepAfter is the calls after the rules, wakeAfter: the status published
	// is its last one.
	stepAfter = "entrySettled..publishStatus"
	// stepRest is what no other step covers: what runs on a frame sent, the
	// walk's edge and the keepalive's check.
	stepRest = "rest"
)

// lateness is what the loop keeps to tell how late a timed wakeup ran and
// what held it (docs/home.md, "Late wakeups (#1287)"). Run's goroutine owns
// it.
type lateness struct {
	// since is when the latest arm began. A deadline that arm left already
	// past counts from it: it was hidden until then (the landing's clamp),
	// so the loop was not late for the time before.
	since time.Time
	// missed is how long the timer stood due when arms other than the timer's
	// won the select, since the last timer arm: the deadline read after them
	// may be a later one, which would hide that time.
	missed time.Duration
	// missedName names the first deadline missed counted, "" while it
	// counted none.
	missedName string
	// slow is the longest arm since the last timer arm began, that arm
	// included.
	slow slowArm
	// marked is where the timer arm's latest step ended, step and stepTook
	// are its longest one and what that took.
	marked   time.Time
	step     string
	stepTook time.Duration
}

// begin starts the steps of a timer arm that began at now.
func (l *lateness) begin(now time.Time) {
	l.marked, l.step, l.stepTook = now, "", 0
}

// mark ends at the instant at the step that ran since the last one ended.
func (l *lateness) mark(at time.Time, step string) {
	if took := at.Sub(l.marked); took >= l.stepTook {
		l.step, l.stepTook = step, took
	}
	l.marked = at
}

// slowArm is one arm of the loop and what it did.
type slowArm struct {
	kind string
	took time.Duration
	// rule is the rule of the arm's decision, "" when it made none.
	rule string
	// step is the longest step of the timer arm and stepTook what it took;
	// any other arm is one step, under its own kind.
	step     string
	stepTook time.Duration
	// swimWait and swimSearch are how long its swim searches waited for the
	// process's swim-out gate and ran under it.
	swimWait, swimSearch time.Duration
}

// from is the instant a wakeup of the timer set for due is counted from.
func (l *lateness) from(due time.Time) time.Time {
	if l.since.After(due) {
		return l.since
	}
	return due
}

// ran records the arm kind that began at start, the timer being set for due,
// the deadline named name (the zero time at the start, which sets none).
func (b *Brain) ran(kind string, start, due time.Time, name string) {
	l := &b.lag
	if kind != armTimer && !due.IsZero() {
		if stood := start.Sub(l.from(due)); stood > 0 {
			if l.missedName == "" {
				l.missedName = name
			}
			l.missed += stood
		}
	}
	l.since = start
	end := b.clock.Now()
	a := slowArm{kind: kind, took: end.Sub(start)}
	if kind == armTimer {
		l.mark(end, stepRest)
		a.rule, a.step, a.stepTook = b.decided, l.step, l.stepTook
	} else {
		a.step, a.stepTook = kind, a.took
	}
	if b.swimTimes != nil {
		a.swimWait, a.swimSearch = b.swimTimes()
	}
	if a.took >= l.slow.took {
		l.slow = a
	}
}

// woke is the start of the timer arm: the timer set for due fired at now. It
// records how late the wakeup ran, and a late one gets a line that names the
// deadline and the longest arm before it, a bounded number of them over the
// process (botmetrics.Bot.LateLine). The deadline is the first one another
// arm ran past, since that arm may have set a later one, else the one the
// timer was set for: it runs before the arm changes anything.
func (b *Brain) woke(now, due time.Time) {
	l := &b.lag
	late := now.Sub(l.from(due)) + l.missed
	b.metrics.WakeLag(late)
	if b.metrics.LateLine(late, now) {
		deadline := l.missedName
		if deadline == "" {
			_, deadline = b.deadline()
		}
		b.log.Warn("bot woke late", "late", late, "deadline", deadline,
			"arm", l.slow.kind, "arm_took", l.slow.took, "rule", l.slow.rule,
			"step", l.slow.step, "step_took", l.slow.stepTook,
			"swim_wait", l.slow.swimWait, "swim_search", l.slow.swimSearch)
	}
	l.missed, l.missedName, l.slow = 0, "", slowArm{}
}
