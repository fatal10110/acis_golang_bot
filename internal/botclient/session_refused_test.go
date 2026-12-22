package botclient

import (
	"errors"
	"testing"
)

// TestSessionStopsWhenItsBrainIsRefused: a constructor that refuses the
// configuration (BotConfig.NewSession) ends the bot at its first session with
// ErrBrainRefused and the constructor's reason, with no second login: a
// refusal repeats at every session, and each retry would be a login.
func TestSessionStopsWhenItsBrainIsRefused(t *testing.T) {
	n := &fakeNet{games: []gameScript{serverCloseEnd, serverCloseEnd}}
	b, clock, ctx := startBot(t, true, n)
	reason := errors.New("no such feature")
	calls := 0
	b.newSession = func(*World, *Events, Sender, Clock, BrainConfig) (SessionBrain, error) {
		calls++
		return nil, reason
	}
	err := runBot(ctx, b, clock)
	if !errors.Is(err, ErrBrainRefused) || !errors.Is(err, reason) {
		t.Fatalf("Run = %v, want ErrBrainRefused wrapping the reason", err)
	}
	if calls != 1 || n.entered != 1 {
		t.Fatalf("constructor calls = %d, sessions = %d; want 1, 1", calls, n.entered)
	}
	checkJoined(t, n)
}

// TestSessionPlaysTheBrainOfItsConstructor: a bot with NewSession plays what
// it returns, and Run's end is the session's end.
func TestSessionPlaysTheBrainOfItsConstructor(t *testing.T) {
	n := &fakeNet{games: []gameScript{serverCloseEnd}, cancelAt: 1}
	b, clock, ctx := startBot(t, true, n)
	var built []*Brain
	b.newSession = func(w *World, q *Events, out Sender, c Clock, cfg BrainConfig) (SessionBrain, error) {
		br := NewBrain(w, q, out, c, cfg)
		built = append(built, br)
		return br, nil
	}
	b.newBrain = func(*World, *Events, Sender, Clock, BrainConfig) *Brain {
		t.Error("NewBrain called beside NewSession")
		return nil
	}
	if err := runBot(ctx, b, clock); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}
	if len(built) == 0 {
		t.Fatal("the session's constructor was not called")
	}
	checkJoined(t, n)
}
