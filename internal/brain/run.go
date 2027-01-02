package brain

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

// Run plays until done closes or the session ends. Closing logout asks the
// brain to log out: it sends Logout and waits for the answer inside the loop,
// playing on and asking again every logoutRetry while the server refuses
// (ActionFailed with no LeaveWorld within botclient.LogoutRefusalGrace).
//
// Run returns what the present brain's Run returns for each end: nil after
// done closes or after the LeaveWorld that answers a Logout the bot asked
// for; botclient.ErrCommandedLogout when a GM command asked for that Logout;
// and an error for a LeaveWorld it did not ask for (ErrLeftWorld),
// ServerClose (ErrServerClose), the connection ending (ErrConnLost, with the
// reader's cause), a Logout left unanswered (ErrLogoutTimeout) and a failed
// send. The session closes the connection and joins its reader afterwards in
// every case.
//
// Run is the brain's goroutine and starts none: the arms below run on it, one
// at a time, each followed by the next wake's time. Before it returns, on
// every path, the timer stops, the stop column gives back what the bot
// claimed, and the end list runs.
func (b *Brain) Run(done, logout <-chan struct{}) error {
	started := b.clock.Now()
	b.start(started)
	defer b.finish()
	b.ran(armStart, started, time.Time{}, "")
	due, name := b.deadline()
	timer := b.clock.NewTimer(due.Sub(b.clock.Now()))
	defer timer.Stop()
	batch := make([]botclient.Event, 0, 64)
	for {
		var err error
		var arm string
		var now time.Time
		select {
		case <-done:
			return nil
		case <-logout:
			logout = nil
			arm, now = armLogout, b.clock.Now()
			b.requestLogout(now)
		case <-b.queue.Ready():
			batch = b.queue.Drain(batch[:0])
			arm, now = armEvents, b.clock.Now()
			err = b.queueArm(batch, now)
			clear(batch)
		case v := <-b.verdicts:
			arm, now = armVerdict, b.clock.Now()
			b.obey(v, now)
		case m := <-b.mailbox:
			arm, now = armMail, b.clock.Now()
			b.mail(m, now)
		case <-timer.C():
			// The timer and the queue are both ready after a stall, and select
			// picks either: the events queued meanwhile are applied first, so
			// the decision is never made on a world as old as the stall, nor
			// a deadline spent that an unread answer would have cleared.
			arm, now = armTimer, b.clock.Now()
			batch, err = b.timerArm(batch, now, due)
		}
		b.ran(arm, now, due, name)
		if errors.Is(err, errLoggedOut) {
			return nil
		}
		if err != nil {
			return err
		}
		due, name = b.deadline()
		timer.Reset(max(due.Sub(b.clock.Now()), 0))
	}
}

// finish is what runs when Run returns, after the timer stops: the stop
// column, which gives back the party claim, the market and craft board
// entries and the spot, then the end list (an inspect still waiting is
// answered with the model as it stands).
func (b *Brain) finish() {
	for _, stop := range b.stops {
		stop()
	}
	now := b.clock.Now()
	for _, end := range b.ends {
		end(now)
	}
}

// queueArm is the queue arm: batch is what the reader queued, drained at now.
func (b *Brain) queueArm(batch []botclient.Event, now time.Time) error {
	b.metrics.Drained(len(batch))
	return b.events(batch, now)
}

// timerArm is the timer arm: the timer that was due at due fired at now. It
// applies the events queued meanwhile, then wakes. batch is the loop's buffer
// for them, which it returns emptied.
func (b *Brain) timerArm(batch []botclient.Event, now, due time.Time) ([]botclient.Event, error) {
	b.woke(now, due)
	b.lag.begin(now)
	batch = b.takeQueued(batch[:0])
	var err error
	if len(batch) > 0 {
		err = b.events(batch, now)
		clear(batch)
		b.lag.mark(b.clock.Now(), stepEvents)
	}
	if err == nil {
		err = b.wake(now)
	}
	return batch, err
}

// takeQueued appends the events queued so far to dst for a timed wakeup to
// apply before it decides, and takes the queue's wakeup signal, so the loop's
// next pass does not drain an empty queue. It counts the drain only when it
// found events. The queue is drained whatever the signal says: the reader
// signals after it queues.
func (b *Brain) takeQueued(dst []botclient.Event) []botclient.Event {
	select {
	case <-b.queue.Ready():
	default:
	}
	dst = b.queue.Drain(dst)
	if len(dst) > 0 {
		b.metrics.Drained(len(dst))
	}
	return dst
}

// start readies the brain to play from now: the pacer's full bucket and the
// first tick, then the features' starts. The first tick draws from the rng
// once, as the present brain's start does.
func (b *Brain) start(now time.Time) {
	b.pace = botclient.NewPacer(now)
	b.nextTick = now.Add(b.tickDelay())
	// The build fact is the starts' to read (the status's forced snapshot
	// shows the role the bot plays): published before them, as before a
	// decision.
	b.publishBuild()
	for _, start := range b.starts {
		start(now)
	}
}

// mail is the mail arm: a panel command or inspect the bot's mailbox holds.
// The features that carry them out are the orders and the inspect; with one
// off, the panel gets its refusal at once instead of waiting on an answer
// that cannot come (ErrNoCommands for a command, a closed reply for an
// inspect, as Bot.stop gives).
func (b *Brain) mail(m botclient.Mail, now time.Time) {
	if reply := m.Inspect(); reply != nil {
		if b.inspect == nil {
			close(reply)
			return
		}
		b.inspect(m, now)
		return
	}
	if b.command == nil {
		select {
		case m.Answer() <- ErrNoCommands:
		default:
		}
		return
	}
	b.command(m, now)
}

// obey is the verdict arm: the authority's database check answered a command
// of a whisper. With no orders feature to carry it out the verdict is
// dropped.
func (b *Brain) obey(v botclient.Verdict, now time.Time) {
	if b.verdict != nil {
		b.verdict(v, now)
	}
}

// events is the event arm: it applies a batch received at now. For each
// event the record resets, the event's before list runs, World.Apply, the
// after list (the build fact published again after Apply), then the kernel's own arms (the ends of a session, a refused
// Logout, a landing), and last the reaction the event arms. The first event
// about the bot arms the reaction delay; later ones fold into that decision.
func (b *Brain) events(batch []botclient.Event, now time.Time) error {
	self := b.world.Self.ObjectID
	for _, ev := range batch {
		b.rec, b.endErr = facts.Record{}, nil
		if e, ok := ev.(botclient.DecodeSkipped); ok {
			b.skipped(e.Key(), e.Length(), 1, "world", e.Err())
			continue
		}
		if b.doors != nil {
			b.doors.Observe(ev)
		}
		b.publishBuild()
		if b.run(b.before, ev, now) {
			return b.endErr
		}
		b.world.Apply(ev, now)
		// A UserInfo may change the class or the level the lists read.
		b.publishBuild()
		if b.run(b.after, ev, now) {
			return b.endErr
		}
		if err := b.arms(ev, self, now); err != nil {
			return err
		}
		switch {
		case !b.rec.PvPAt.IsZero():
			// A PvP event's reaction moves one armed later earlier, never
			// later (D35).
			b.wakeBy(b.rec.PvPAt)
		case b.reactAt.IsZero() && salient(ev, self):
			b.reactAt = now.Add(b.reactDelay())
		}
	}
	return nil
}

// run runs the list lists gives for ev, in order, and reports whether the
// record's stop flag ended it: it ends the event's list and the batch.
func (b *Brain) run(lists func(botclient.Event) []handler, ev botclient.Event, now time.Time) bool {
	if lists == nil {
		return false
	}
	for _, h := range lists(ev) {
		h(ev, now)
		if b.rec.Stop {
			return true
		}
	}
	return false
}

// arms is the kernel's part of an event, where today's handle switch holds
// it: the ends of a session and what bears on the logout and the landing.
func (b *Brain) arms(ev botclient.Event, self int32, now time.Time) error {
	switch e := ev.(type) {
	case botclient.LeaveWorld:
		switch {
		case b.logout.Commanded:
			return botclient.ErrCommandedLogout
		case b.logout.Requested:
			return errLoggedOut
		}
		return botclient.ErrLeftWorld
	case botclient.ServerClose:
		return botclient.ErrServerClose
	case botclient.ConnLost:
		return fmt.Errorf("%w: %w", botclient.ErrConnLost, e.Err())
	case botclient.ActionFailed:
		// A refused Logout answers no LeaveWorld: the wait for one is cut to
		// the refusal's grace.
		if l := &b.logout; l.Pending && !l.refused {
			l.refused = true
			if grace := now.Add(botclient.LogoutRefusalGrace); grace.Before(l.deadline) {
				l.deadline = grace
			}
		}
	case botclient.TeleportToLocation:
		// A Fast teleport is an in-place correction with no loading screen:
		// the server never takes the character out of the world for it
		// (instant_teleport.go), so it asks no Appearing.
		if e.ObjectID == self {
			b.appearing = b.appearing || !e.Fast
			if !e.Fast {
				// A teleport made right after a landing (one the server held
				// for it) asks its own Appearing at the reaction to it.
				b.landingUntil = time.Time{}
			}
		}
	case botclient.UserInfo:
		if !b.landingUntil.IsZero() {
			// Landed: the objects around the landing point came first. The
			// decision the landing held is due now, or at the reaction to a
			// teleport read with it.
			b.landingUntil, b.nextTick = time.Time{}, now
		}
	}
	return nil
}

// salient reports whether ev is news about the bot it should react to.
func salient(ev botclient.Event, self int32) bool {
	switch e := ev.(type) {
	case botclient.Die:
		return e.ObjectID == self
	case botclient.Revive:
		return e.ObjectID == self
	case botclient.StatusUpdate:
		return e.ObjectID == self
	case botclient.AutoAttackStart:
		return e.ObjectID == self
	case botclient.AutoAttackStop:
		return e.ObjectID == self
	case botclient.TargetUnselected:
		return e.ObjectID == self
	case botclient.TeleportToLocation:
		return e.ObjectID == self
	case botclient.MyTargetSelected, botclient.AskJoinParty, botclient.AskJoinPledge, botclient.ConfirmDlg, botclient.NpcHtmlMessage,
		botclient.AcquireSkillList, botclient.AcquireSkillInfo, botclient.AcquireSkillDone, botclient.BuyList, botclient.SellList,
		botclient.PrivateStoreManageListSell, botclient.HennaEquipList:
		return true
	case botclient.SendTradeRequest, botclient.TradeStart, botclient.TradeOwnAdd, botclient.TradeOtherAdd, botclient.TradePressOtherOk:
		return true
	case botclient.Attack:
		return e.AttackerID != self && slices.ContainsFunc(e.Hits, func(h botclient.AttackHit) bool { return h.TargetID == self })
	case botclient.MagicSkillUse:
		return e.CasterID != self && e.TargetID == self
	case botclient.RelationChanged:
		// A player flagging or unflagging may change whom the bot fights.
		return true
	}
	return false
}

// skipped counts n frames the bot skipped because they failed to decode, in
// the world or in the EnterWorld burst (where), and logs the first skip of each
// opcode in the session as an error with the first frame's length; no payload
// byte is logged. The run goroutine owns decodeLogged, or newBrain before it.
func (b *Brain) skipped(k skipKey, length int, n uint64, where string, err error) {
	b.metrics.DecodeErrors(k.Op(), k.Sub(), n)
	id := opcodeID{k.Op(), k.Sub()}
	if b.decodeLogged[id] {
		return
	}
	if b.decodeLogged == nil {
		b.decodeLogged = make(map[opcodeID]bool)
	}
	b.decodeLogged[id] = true
	b.log.Error("undecodable packet skipped: the world model may be stale",
		"opcode", k.String(), "length", length, "count", n, "in", where, "err", err)
}

// skipKey is what botclient names the opcode of a skipped frame by
// (DecodeSkipped.Key, the keys of BurstSkips).
type skipKey interface {
	Op() byte
	Sub() uint16
	String() string
}

// opcodeID is an opcode and its sub-opcode: what decodeLogged is keyed by.
type opcodeID struct {
	op  byte
	sub uint16
}

// skippedInBurst logs and counts the EnterWorld burst frames NewWorld skipped
// (BrainConfig.BurstSkips), as the present brain does when it is built.
func (b *Brain) skippedInBurst(skips botclient.BurstSkips) {
	for k, s := range skips {
		b.skipped(k, s.Length(), s.Count(), "burst", s.Err())
	}
}

// action is an Action of kind with its payload.
func action(kind botclient.ActionKind, payload []byte) botclient.Action {
	var a botclient.Action
	a.SetKind(kind)
	a.SetPayload(payload)
	return a
}

// wake runs whatever is due at now: the logout steps, a decision, the
// keepalive. While a Logout waits for its answer the bot makes no decision.
// After a loading-screen teleport the decision is the reaction to it and
// Appearing goes out first; until it is out, the bot sends nothing else, and
// the next decision waits for the landing it asks.
func (b *Brain) wake(now time.Time) error {
	b.decided = ""
	for _, f := range b.wakeFirst {
		if err := f(now); err != nil {
			return err
		}
	}
	l := &b.logout
	if !l.giveUpAt.IsZero() && !now.Before(l.giveUpAt) {
		return botclient.ErrLogoutTimeout
	}
	if l.Pending {
		if now.Before(l.deadline) {
			return nil
		}
		if !l.refused {
			return botclient.ErrLogoutTimeout
		}
		l.Pending, l.refused = false, false
		l.retryAt = now.Add(logoutRetry)
	}
	if l.Requested && !now.Before(l.retryAt) {
		sent, err := b.send(action(botclient.ActLogout, botwire.EncodeLogout()), now)
		if err != nil {
			return err
		}
		if !sent {
			l.retryAt = now.Add(time.Second / botclient.FrameRate)
		} else {
			l.Pending, l.deadline = true, now.Add(b.cfg.LogoutTimeout)
			return nil
		}
	}
	if !now.Before(b.decisionAt()) {
		// The wake sources are spent here, before Appearing may postpone the
		// decision, so they cannot keep decisionAt past due.
		for _, w := range b.wakes {
			w.spend(now)
		}
		if b.appearing {
			sent, err := b.send(action(botclient.ActAppear, botwire.EncodeAppearing()), now)
			if err != nil {
				return err
			}
			if !sent {
				b.reactAt = now.Add(time.Second / botclient.FrameRate)
				return nil
			}
			// The decision waits for the landing: a prompt answered now would
			// find nobody in sight.
			b.reactAt, b.landingUntil = time.Time{}, now.Add(landingTimeout)
			return nil
		}
		// Past here a landing still awaited timed out: the bot decides on
		// what it has.
		b.landingUntil = time.Time{}
		b.reactAt = time.Time{}
		b.nextTick = now.Add(b.tickDelay())
		b.publishBuild()
		var a botclient.Action
		if b.decide != nil {
			b.decided, a = b.decide(now)
		}
		if a.Kind() != botclient.ActHold {
			b.deciding = true
			_, err := b.send(a, now)
			b.deciding = false
			if err != nil {
				return err
			}
		}
		// The decision spent reactAt: an arena opponent's walk still heading
		// for the swing margin wakes the guards again.
		if b.edge != nil {
			if t := b.edge(now); !t.IsZero() {
				b.wakeBy(t)
			}
		}
	}
	if !b.appearing && now.Sub(b.pace.LastSent()) >= botclient.KeepaliveAfter {
		s := &b.world.Self
		ka := action(botclient.ActKeepalive, botwire.EncodeValidatePosition(s.Position(now), s.Heading))
		if _, err := b.send(ka, now); err != nil {
			return err
		}
	}
	return nil
}

// decisionAt is when the next decision is due: the reaction to an event or
// the regular tick, or a feature's wake source when that comes sooner, and
// never before a landing awaited times out.
func (b *Brain) decisionAt() time.Time {
	t, _ := b.decision()
	return t
}

// decision is decisionAt and the name of the deadline that sets it.
func (b *Brain) decision() (time.Time, string) {
	t, name := b.nextTick, "tick"
	if !b.reactAt.IsZero() {
		t, name = b.reactAt, "react"
	}
	for _, w := range b.wakes {
		if at, ok := w.due(); ok && at.Before(t) {
			t, name = at, w.name
		}
	}
	if t.Before(b.landingUntil) {
		t, name = b.landingUntil, "landing"
	}
	return t, name
}

// due is when the loop must wake next.
func (b *Brain) due() time.Time {
	t, _ := b.deadline()
	return t
}

// deadline is due and the name of the deadline that sets it, which the
// late-wakeup line reports.
func (b *Brain) deadline() (time.Time, string) {
	l := &b.logout
	var t time.Time
	var name string
	if l.Pending {
		t, name = l.deadline, "logout-answer"
	} else {
		t, name = b.decision()
		if l.Requested && l.retryAt.Before(t) {
			t, name = l.retryAt, "logout-retry"
		}
		if k := b.pace.LastSent().Add(botclient.KeepaliveAfter); !b.appearing && k.Before(t) {
			t, name = k, "keepalive"
		}
	}
	if !l.giveUpAt.IsZero() && l.giveUpAt.Before(t) {
		t, name = l.giveUpAt, "logout-limit"
	}
	for _, due := range b.loopDue {
		if at, ok := due(); ok && at.Before(t) {
			t, name = at, "inspect"
		}
	}
	return t, name
}

// send writes a's packet if the pacer lets it go out, reporting whether it
// did. It is the one place a frame leaves, and the present pacer
// (botclient.Pacer: FrameRate frames a second, the gates of the kinds the
// server flood-protects, a keepalive after KeepaliveAfter) bounds it. The
// pacer reads and stamps the gate at the write (botclient.WriteInstant), not
// at now, the instant the pass decided: a pass that stalled must not let a
// frame leave inside its gate (#1383).
func (b *Brain) send(a botclient.Action, now time.Time) (bool, error) {
	g := a.Gate()
	// The pacer's two readings are the send's bounds for the late-wakeup line.
	at := botclient.WriteInstant(b.clock, now)
	b.lag.mark(at, stepRest)
	if !b.pace.Allow(g, at) {
		b.metrics.Paced()
		return false, nil
	}
	if err := b.out.Send(a.Payload()); err != nil {
		return false, fmt.Errorf("send game packet: %w", err)
	}
	at = botclient.WriteInstant(b.clock, now)
	b.lag.mark(at, stepSend)
	b.pace.Sent(g, at)
	b.metrics.Sent()
	if a.Kind() == botclient.ActAppear {
		b.appearing, b.appearedAt = false, now
	}
	for _, hook := range b.sentHooks {
		hook(a, now)
	}
	return true, nil
}
