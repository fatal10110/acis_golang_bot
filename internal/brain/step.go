package brain

import (
	"errors"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/rest"
)

// The arms of Run as exported methods, and the constructor of the spec suite.
//
// The spec suite's driver (internal/botclient, driver_test.go) is test code of
// package botclient, which can never import this package, so it steps a brain
// through the arms as exported methods: the present brain gets an adapter in
// the driver, and this brain has them here (docs/composition.md, BT1, "A
// second brain"). They are thin: each is the unexported arm Run calls, so the
// driver runs what Run runs, in the order its caller keeps. Nothing but the
// spec suite calls them: Run is the brain's goroutine, and an arm called from
// another goroutine, or off Run's order, breaks the ownership Run keeps.

// NewPartial is New for the spec suite alone: the brain with the features of
// its table that the persona names, and no refusal for a feature the persona
// names that the table lacks. The suite runs the specs of the features a brain
// has (docs/composition.md, "What holds for every profile") over the specs'
// own configuration, which names every feature, so the constructor that
// refuses such a set (ErrMissingFeature, NB2) cannot build it. A profile
// builds with New.
func NewPartial(w *botclient.World, q *botclient.Events, out botclient.Sender, clock botclient.Clock, cfg botclient.BrainConfig) *Brain {
	return newBrain(w, q, out, clock, cfg, features())
}

// Tags are the names the specs of the brain's features carry in their
// "Features:" line (docs/new-brain.md section 2), kernel apart, which every
// brain has: the suite registers a spec on this brain when each of its tags is
// one of these or kernel.
func Tags() []string {
	var tags []string
	for _, e := range features() {
		tags = append(tags, e.tags...)
	}
	return tags
}

// Start is the start of Run: the pacer's full bucket, the first tick and the
// features' starts, at now.
func (b *Brain) Start(now time.Time) { b.start(now) }

// Due is when Run's timer would fire next.
func (b *Brain) Due() time.Time { return b.due() }

// QueueArm is Run's queue arm over batch, which the reader queued, at now.
// end is set when Run returns after it, with err: nil for the LeaveWorld that
// answers a Logout the bot asked for.
func (b *Brain) QueueArm(batch []botclient.Event, now time.Time) (end bool, err error) {
	return ends(b.queueArm(batch, now))
}

// TimerArm is Run's timer arm at now, the timer having been due at due. It
// returns the rule of the decision the wake made, "" for none, and end and err
// as QueueArm does.
func (b *Brain) TimerArm(now, due time.Time) (rule string, end bool, err error) {
	_, err = b.timerArm(nil, now, due)
	end, err = ends(err)
	return b.decided, end, err
}

// ends reads what an arm returned as Run does: the logout the bot asked for
// ends it with nil, any other error ends it with that error.
func ends(err error) (bool, error) {
	if errors.Is(err, errLoggedOut) {
		return true, nil
	}
	return err != nil, err
}

// FrameRule is the rule of the decision that is writing the frame being sent,
// "" for a frame no rule writes (a keepalive, a Logout). It is for a sender
// to read while Send runs.
func (b *Brain) FrameRule() string {
	if b.deciding {
		return b.decided
	}
	return ""
}

// KeepRest starts the rest a rule other than rest sets (the crafter's short MP, Rest.Keep): the
// seam a spec holds the bot to a rest that no rule of its own began with. Off: nothing.
func (b *Brain) KeepRest() { peek[*rest.Rest](b, "rest").Keep() }

// MailWaiting is how many mails of the bot's mailbox wait for the loop.
func (b *Brain) MailWaiting() int { return len(b.mailbox) }

// MailArm is Run's mail arm for the oldest mail the bot's mailbox holds. It
// reports whether there was one.
func (b *Brain) MailArm(now time.Time) bool {
	select {
	case m := <-b.mailbox:
		b.mail(m, now)
		return true
	default:
		return false
	}
}

// VerdictsWaiting is how many verdicts of the authority wait for the loop.
func (b *Brain) VerdictsWaiting() int { return len(b.verdicts) }

// VerdictArm is Run's verdict arm for the oldest verdict waiting. It reports
// whether there was one.
func (b *Brain) VerdictArm(now time.Time) bool {
	select {
	case v := <-b.verdicts:
		b.obey(v, now)
		return true
	default:
		return false
	}
}

// RequestLogout is Run's logout arm: the session asked to log out at now.
func (b *Brain) RequestLogout(now time.Time) { b.requestLogout(now) }

// Finish is what Run runs when it returns: the stop column, then the end
// list.
func (b *Brain) Finish() { b.finish() }
