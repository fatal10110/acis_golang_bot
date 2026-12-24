package playerhunting

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

var duelsOn = botclient.PvPPolicy{Duels: true}

// TestAnswerDuel: a persona that takes duels answers yes at the PvP reaction when it may duel
// and the challenger is no bot, and no at once when not; one that takes none matches nothing.
func TestAnswerDuel(t *testing.T) {
	tests := []struct {
		name       string
		policy     botclient.PvPPolicy
		challenger string
		party      bool
		setup      func(r *rig)
		want       string // "yes", "no", "none"
	}{
		{name: "ready", policy: duelsOn, challenger: foeName, want: "yes"},
		{name: "the mode is off", challenger: foeName, want: "none"},
		{name: "the challenger is a bot", policy: duelsOn, challenger: "FoeBot", want: "no"},
		{name: "in the combat stance", policy: duelsOn, challenger: foeName, setup: func(r *rig) { r.w.Self.InCombat = true }, want: "no"},
		{name: "HP under half", policy: duelsOn, challenger: foeName, setup: func(r *rig) { r.w.Self.HP = 49 }, want: "no"},
		{name: "MP at half", policy: duelsOn, challenger: foeName, setup: func(r *rig) { r.w.Self.MP = 50 }, want: "yes"},
		{name: "flagged", policy: duelsOn, challenger: foeName, setup: func(r *rig) { r.w.Self.PvPFlag = 1 }, want: "no"},
		{name: "with karma", policy: duelsOn, challenger: foeName, setup: func(r *rig) { r.w.Self.Karma = 5 }, want: "no"},
		{name: "in a store", policy: duelsOn, challenger: foeName, setup: func(r *rig) { r.w.Self.StoreType = 1 }, want: "no"},
		{name: "a party duel with no party", policy: duelsOn, challenger: foeName, party: true, want: "no"},
		{name: "its own challenge is out", policy: duelsOn, challenger: foeName, setup: func(r *rig) { r.p.DuelRef(t0).Challenged = true }, want: "no"},
		{
			name: "an unexplained 1940 holds its answers", policy: duelsOn, challenger: foeName,
			setup: func(r *rig) { r.h.UnableToDuel(t0) }, want: "no",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.policy, datapack.Zones{}, nil)
			r.player(foeID, tt.challenger, botclient.Point{X: 30})
			r.feed(botclient.ExDuelAskStart{Requester: tt.challenger, Party: tt.party}, t0)
			if tt.setup != nil {
				tt.setup(r)
			}
			_, due, _ := r.p.Asked()
			if tt.want == "yes" {
				if a, ok := r.h.AnswerDuel(t0); ok {
					t.Fatalf("the yes goes out before the reaction: %v", a.Kind())
				}
				if !due.After(t0) {
					t.Fatalf("the reaction is due at %v, want after the challenge", due)
				}
			}
			a, ok := r.h.AnswerDuel(due)
			switch {
			case tt.want == "none" && ok, tt.want == "yes" && (!ok || !isAnswer(a, tt.party, true)), tt.want == "no" && (!ok || !isAnswer(a, tt.party, false)):
				t.Errorf("AnswerDuel = %v %v, want %s", a.Kind(), ok, tt.want)
			}
			if tt.want == "no" {
				if a, ok := r.h.AnswerDuel(t0); !ok || !isAnswer(a, tt.party, false) {
					t.Errorf("the no waits for the reaction: %v %v", a.Kind(), ok)
				}
			}
			if _, ok := r.h.AnswerDuel(at(pvp.AskOpen + time.Second)); ok {
				t.Error("a challenge open past its time is answered")
			}
		})
	}
}

// TestDuelBlock: a 1940 its own pre-checks cannot explain holds the bot's answers for
// duelBlockHold, or until it moved duelBlockMove away; one they explain holds nothing.
func TestDuelBlock(t *testing.T) {
	r := newRig(t, duelsOn, datapack.Zones{}, nil)
	r.w.Self.InCombat = true
	r.h.UnableToDuel(t0)
	r.w.Self.InCombat = false
	if !r.h.mayDuel(t0) {
		t.Error("a 1940 the combat stance explains holds the bot")
	}
	r.h.UnableToDuel(t0)
	if r.h.mayDuel(t0.Add(time.Second)) {
		t.Error("an unexplained 1940 holds nothing")
	}
	if !r.h.mayDuel(t0.Add(botclient.DuelBlockHold)) {
		t.Error("the hold outlasts duelBlockHold")
	}
	r.h.UnableToDuel(t0)
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: botclient.DuelBlockMove + 1}, Fast: true}, t0.Add(time.Second))
	if !r.h.mayDuel(t0.Add(time.Second)) {
		t.Error("the hold outlasts the bot's walk away from where it came")
	}
}

// TestChallengeWhisper: a whispered duel is challenged at the PvP reaction, once the bot is free
// to duel, and the challenge the bot sent holds the next one challengeEvery and the player
// challengeSameEvery.
func TestChallengeWhisper(t *testing.T) {
	r := newRig(t, duelsOn, datapack.Zones{}, nil)
	r.player(foeID, foeName, botclient.Point{X: 30})
	due := r.whisper(foeName)
	if _, ok := r.h.ChallengeRule(t0); ok {
		t.Error("the whisper is answered before its reaction")
	}
	a, ok := r.h.ChallengeRule(due)
	if !ok || !isStart(a, foeName, false) || a.Object() != foeID {
		t.Fatalf("ChallengeRule = %v %v, want the challenge of %s", a.Kind(), ok, foeName)
	}
	r.h.ChallengeSent(a, due)
	if d := r.p.Duel(due); d.Phase != pvp.DuelAsked || d.Name != foeName || !d.Challenged || d.Party {
		t.Errorf("duel %+v after the challenge, want asked and challenged by the bot", d)
	}
	if !r.h.recent(foeName, due.Add(time.Minute)) || r.h.recent(foeName, due.Add(botclient.ChallengeSameEvery)) {
		t.Error("the player is challenged again within the same-player window, or not held for it")
	}
	// The duel is over: the next whisper waits challengeEvery from the last challenge.
	r.feed(botclient.SystemMessage{ID: botclient.MsgS1DeclinedYourDuel, Text: [2]string{foeName}}, due.Add(time.Second))
	if !r.h.find.held.Held(foeName, due.Add(time.Hour)) || r.h.find.held.Held(foeName, due.Add(botclient.DeclineHold+time.Minute)) {
		t.Error("the decline did not hold the player's challenges for declineHold")
	}
	again := due.Add(time.Minute)
	var tell botclient.Tell
	tell.SetName("other")
	r.player(foeID+1, "other", botclient.Point{X: 40})
	r.h.HeardDuel(tell, again)
	if _, ok := r.h.ChallengeRule(r.h.find.whisper.due); ok {
		t.Error("a challenge goes out within challengeEvery of the last")
	}
}

// TestWhisperDropped: a whisper heard in combat stance is dropped, as is one waiting when the
// bot's auto-attack starts or that the rule reaches whisperLapse late.
func TestWhisperDropped(t *testing.T) {
	r := newRig(t, duelsOn, datapack.Zones{}, nil)
	r.player(foeID, foeName, botclient.Point{X: 30})
	r.w.Self.InCombat = true
	r.whisper(foeName)
	if r.h.find.whisper.name != "" {
		t.Error("a whisper heard in combat stance is kept")
	}
	r.w.Self.InCombat = false
	due := r.whisper(foeName)
	r.h.WhisperDropped()
	if _, ok := r.h.ChallengeRule(due); ok {
		t.Error("a whisper dropped by the auto-attack start is answered")
	}
	due = r.whisper(foeName)
	if _, ok := r.h.ChallengeRule(due.Add(botclient.WhisperLapse + time.Second)); ok {
		t.Error("a whisper reached past its lapse is answered")
	}
	if r.h.find.whisper.name != "" {
		t.Error("a whisper past its due is kept")
	}
}

// TestChallengeHoldsBack: a whisper is not challenged while a monster is on the bot, from a bot
// or a player of ground a duel may not stand on, nor with the mode off.
func TestChallengeHoldsBack(t *testing.T) {
	town := datapack.Zones{Towns: []datapack.Zone{box(-500, 500, -500, 500)}}
	tests := []struct {
		name   string
		policy botclient.PvPPolicy
		zones  datapack.Zones
		foe    string
		pos    botclient.Point
	}{
		{name: "the mode is off", foe: foeName, pos: botclient.Point{X: 30}},
		{name: "the foe is a bot", policy: duelsOn, foe: "FoeBot", pos: botclient.Point{X: 30}},
		{name: "the foe is beyond the range", policy: duelsOn, foe: foeName, pos: botclient.Point{X: botclient.DuelRange + 1}},
		{name: "the foe stands in a town", policy: duelsOn, zones: town, foe: foeName, pos: botclient.Point{X: 30}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.policy, tt.zones, nil)
			r.player(foeID, tt.foe, tt.pos)
			due := r.whisper(tt.foe)
			if a, ok := r.h.ChallengeRule(due); ok {
				t.Errorf("ChallengeRule = %v, want no match", a.Kind())
			}
		})
	}
	t.Run("a monster attacks the bot", func(t *testing.T) {
		r := newRig(t, duelsOn, datapack.Zones{}, map[int32]datapack.NPC{20001: {Type: "Monster", Level: 20}})
		r.player(foeID, foeName, botclient.Point{X: 30})
		r.feed(botclient.NPCInfo{ObjectID: mobID, NPCID: 20001, Attackable: true, Pos: botclient.Point{X: 50}}, t0)
		r.feed(botclient.Attack{AttackerID: mobID, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}, t0)
		due := r.whisper(foeName)
		if _, ok := r.h.ChallengeRule(due); ok {
			t.Error("a challenge goes out under a monster's attack")
		}
	})
}

// TestHuntHoldsBack: the hunt matches nothing out of its modes, in combat stance, with karma, in a
// duel, in a town, or with the bot carried; and names no player with nothing to hunt.
func TestHuntHoldsBack(t *testing.T) {
	hunt := botclient.PvPPolicy{Hunt: true, FightFlagged: true}
	town := datapack.Zones{Towns: []datapack.Zone{box(-500, 500, -500, 500)}}
	tests := []struct {
		name   string
		policy botclient.PvPPolicy
		zones  datapack.Zones
		setup  func(r *rig)
	}{
		{name: "the modes are off"},
		{name: "nothing in sight", policy: hunt},
		{name: "in combat stance", policy: hunt, setup: func(r *rig) { r.w.Self.InCombat = true }},
		{name: "with karma", policy: hunt, setup: func(r *rig) { r.w.Self.Karma = 3 }},
		{name: "dead", policy: hunt, setup: func(r *rig) { r.w.Self.Dead = true }},
		{name: "in a town", policy: hunt, zones: town},
		{name: "in a duel", policy: hunt, setup: func(r *rig) {
			r.feed(botclient.SystemMessage{ID: botclient.MsgYouAcceptedS1Duel, Text: [2]string{foeName}}, t0)
		}},
		{name: "HP under its stand level", policy: hunt, setup: func(r *rig) { r.w.Self.HP = 1 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.policy, tt.zones, nil)
			r.player(foeID, foeName, botclient.Point{X: 30})
			if tt.setup != nil {
				tt.setup(r)
			}
			if a, ok := r.h.HuntRule(t0); ok {
				t.Errorf("HuntRule = %v, want no match", a.Kind())
			}
			if hunted, _ := r.h.Hunted(); hunted != 0 {
				t.Errorf("Hunted = %d, want none", hunted)
			}
		})
	}
}

// TestFriend: a party mate, a command channel mate and a clan mate or ally are the bot's friends, so
// PK mode's pick passes them by.
func TestFriend(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{ForceAttack: true}, datapack.Zones{}, nil)
	r.player(foeID, foeName, botclient.Point{X: 30})
	if r.h.friend(foeID) {
		t.Error("a stranger is a friend")
	}
	r.p.Opponent(foeID).ClanID = 7
	if r.h.friend(foeID) {
		t.Error("another clan's player is a friend")
	}
	r.w.Clan.ID = 7
	if !r.h.friend(foeID) {
		t.Error("a clan mate is no friend")
	}
	r.w.Clan.ID = 0
	r.p.Opponent(foeID).AllyID = 9
	r.w.Self.AllyID = 9
	if !r.h.friend(foeID) {
		t.Error("an ally is no friend")
	}
}
