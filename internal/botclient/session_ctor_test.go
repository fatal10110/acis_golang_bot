package botclient

import "testing"

// TestSessionBuildsItsBrainThroughTheConstructor: a session never builds a
// brain itself; it calls the bot's constructor (BotConfig.NewBrain) once per
// session, with the world and the queue of that session, and plays what it
// returns. A reconnect builds a new brain.
func TestSessionBuildsItsBrainThroughTheConstructor(t *testing.T) {
	n := &fakeNet{games: []gameScript{serverCloseEnd}, cancelAt: 2}
	b, clock, ctx := startBot(t, true, n)
	var built []*Brain
	b.newBrain = func(w *World, q *Events, out Sender, c Clock, cfg BrainConfig) *Brain {
		br := NewBrain(w, q, out, c, cfg)
		built = append(built, br)
		return br
	}
	if err := runBot(ctx, b, clock); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}
	if len(built) != n.entered || len(built) != 2 {
		t.Fatalf("constructor calls = %d, sessions = %d; want 2, 2", len(built), n.entered)
	}
	if built[0] == built[1] {
		t.Error("both sessions played the same brain")
	}
	checkJoined(t, n)
}

// TestNewBotDefaultsToTheBrain: a BotConfig without a constructor plays the
// present brain.
func TestNewBotDefaultsToTheBrain(t *testing.T) {
	n := &fakeNet{}
	b, _, _ := startBot(t, false, n)
	if b.newBrain == nil {
		t.Fatal("a bot without BotConfig.NewBrain has no constructor")
	}
}
