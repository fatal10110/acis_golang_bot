package view

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// partyWorld is a world in a party led by leader (the bot's id when it leads)
// with mates by object id.
func partyWorld(t *testing.T, leader int32, mates ...botclient.PartyMember) *botclient.World {
	t.Helper()
	w := newWorld(t)
	w.Self.Level, w.Self.ClassID, w.Self.HP, w.Self.MaxHP = 40, 10, 50, 100
	w.Party.LeaderID = leader
	w.Party.Members = make(map[int32]*botclient.PartyMate)
	for _, m := range mates {
		w.Party.Members[m.ObjectID] = &botclient.PartyMate{PartyMember: m}
	}
	return w
}

var (
	mateA = botwire.PartyMember{ObjectID: 2, Name: "alpha", Level: 35, ClassID: 11, HP: 30, MaxHP: 60}
	mateB = botwire.PartyMember{ObjectID: 3, Name: "beta", Level: 50, ClassID: 20, HP: 70, MaxHP: 70}
	mateP = botwire.PartyMember{ObjectID: 4, Name: "player", Level: 10, ClassID: 1}
)

func TestPartyReads(t *testing.T) {
	led := partyWorld(t, selfID, mateA, mateB)
	joined := partyWorld(t, 2, mateA, mateB)
	solo := newWorld(t)
	tests := []struct {
		name string
		got  bool
		want bool
	}{
		{"leading as leader", Leading(led), true},
		{"leading as member", Leading(joined), false},
		{"leading alone", Leading(solo), false},
		{"mate by id", PartyMate(led, 3), true},
		{"not a mate by id", PartyMate(led, 99), false},
		{"mate by name", PartyMateNamed(led, "alpha"), true},
		{"not a mate by name", PartyMateNamed(led, "gamma"), false},
		{"no mate in no party", PartyMateNamed(solo, "alpha"), false},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s = %v, want %v", tt.name, tt.got, tt.want)
		}
	}
	for _, tc := range []struct {
		id         int32
		hp, maxHP  int32
		class      int32
		wantHPName string
	}{
		{selfID, 50, 100, 10, "self"},
		{2, 30, 60, 11, "mate"},
		{99, 0, 0, 0, "stranger"},
	} {
		if hp, mx := Vitals(led, tc.id); hp != tc.hp || mx != tc.maxHP {
			t.Errorf("Vitals(%s) = %d/%d, want %d/%d", tc.wantHPName, hp, mx, tc.hp, tc.maxHP)
		}
		if got := ClassOf(led, tc.id); got != tc.class {
			t.Errorf("ClassOf(%s) = %d, want %d", tc.wantHPName, got, tc.class)
		}
	}
}

// TestSlot checks a brain with no link answers as the zero slot.
func TestSlot(t *testing.T) {
	var cfg botclient.BrainConfig
	if got := Slot(&cfg); got != (botclient.Command{}) {
		t.Errorf("Slot without a link = %+v, want zero", got)
	}
	if got := Leaders(&cfg); got != nil {
		t.Errorf("Leaders without a link = %v, want nil", got)
	}
}

func TestSlotReads(t *testing.T) {
	lead := botclient.Command{Kind: botclient.CommandLead, Arg: "alpha beta"}
	join := botclient.Command{Kind: botclient.CommandJoin, Arg: "alpha"}
	led := partyWorld(t, selfID, mateA, mateB, mateP)
	joined := partyWorld(t, 2, mateA, mateB)
	solo := newWorld(t)
	tests := []struct {
		name string
		got  bool
		want bool
	}{
		{"slotted lead", Slotted(lead), true},
		{"slotted join", Slotted(join), true},
		{"slotted none", Slotted(botclient.Command{}), false},
		{"in own party as lead", InBotParty(led, lead), true},
		{"lead slot but another's party", InBotParty(joined, lead), false},
		{"in the named leader's party under a join", InBotParty(joined, join), true},
		{"a join naming another leader", InBotParty(joined, botclient.Command{Kind: botclient.CommandJoin, Arg: "beta"}), false},
		{"no party", InBotParty(solo, lead), false},
		{"no slot", InBotParty(led, botclient.Command{}), false},
		{"leads its bot party", LeadsBotParty(led, lead), true},
		{"a join does not lead", LeadsBotParty(led, join), false},
		{"lead slot, not leading", LeadsBotParty(joined, lead), false},
		{"leads bot members", LeadsBotMembers(led, lead), true},
		{"lead slot naming no member in the window", LeadsBotMembers(led, botclient.Command{Kind: botclient.CommandLead, Arg: "nobody"}), false},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s = %v, want %v", tt.name, tt.got, tt.want)
		}
	}
	if got := SpotWeight(led, lead); got != 4 {
		t.Errorf("SpotWeight leading three mates = %d, want 4", got)
	}
	if got := SpotWeight(led, botclient.Command{}); got != 1 {
		t.Errorf("SpotWeight without a lead slot = %d, want 1", got)
	}
	if lo, hi, ok := BotLevels(led, lead); !ok || lo != 35 || hi != 50 {
		t.Errorf("BotLevels = %d, %d, %v, want 35, 50, true (the player's 10 counts for none)", lo, hi, ok)
	}
	if lo, hi, ok := BotLevels(led, botclient.Command{}); ok || lo != 0 || hi != 0 {
		t.Errorf("BotLevels without a slot = %d, %d, %v, want none", lo, hi, ok)
	}
}

func TestSlotAnswer(t *testing.T) {
	join := botclient.Command{Kind: botclient.CommandJoin, Arg: "alpha beta"}
	leaders := map[string]bool{"gamma": true}
	tests := []struct {
		name      string
		slot      botclient.Command
		leaders   map[string]bool
		requester string
		accept    bool
		ok        bool
	}{
		{"the named leader", join, nil, "alpha", true, true},
		{"another leader of this run", join, leaders, "gamma", false, true},
		{"a stranger is the persona's", join, leaders, "delta", false, false},
		{"no slot, a leader of this run", botclient.Command{}, leaders, "gamma", false, true},
		{"a lead slot never accepts by name", botclient.Command{Kind: botclient.CommandLead, Arg: "alpha"}, nil, "alpha", false, false},
		{"no link", botclient.Command{}, nil, "alpha", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if accept, ok := SlotAnswer(tt.slot, tt.leaders, tt.requester); accept != tt.accept || ok != tt.ok {
				t.Errorf("SlotAnswer = %v, %v, want %v, %v", accept, ok, tt.accept, tt.ok)
			}
		})
	}
}

func TestPartyHuntAndReceiver(t *testing.T) {
	hunt := &botclient.PartyHunt{Receiver: "beta"}
	lead := botclient.Command{Kind: botclient.CommandLead, Arg: "alpha beta", Hunt: hunt}
	led := partyWorld(t, selfID, mateA, mateB)
	tests := []struct {
		name     string
		w        *botclient.World
		slot     botclient.Command
		wantHunt *botclient.PartyHunt
		receiver int32
	}{
		{"a mate is the receiver", led, lead, hunt, 3},
		{"the bot is the receiver", led, botclient.Command{Kind: botclient.CommandLead, Arg: "alpha", Hunt: &botclient.PartyHunt{Receiver: "bot"}}, lead.Hunt, selfID},
		{"no named receiver", led, botclient.Command{Kind: botclient.CommandLead, Arg: "alpha", Hunt: &botclient.PartyHunt{}}, lead.Hunt, 0},
		{"receiver not in the party", led, botclient.Command{Kind: botclient.CommandLead, Arg: "alpha", Hunt: &botclient.PartyHunt{Receiver: "zed"}}, lead.Hunt, 0},
		{"no hunt", led, botclient.Command{Kind: botclient.CommandLead, Arg: "alpha beta"}, nil, 0},
		{"not a lead slot", led, botclient.Command{Kind: botclient.CommandJoin, Arg: "alpha", Hunt: hunt}, nil, 0},
		{"no bot member in the party", partyWorld(t, selfID, mateP), lead, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := PartyHunt(tt.w, tt.slot)
			if tt.wantHunt == nil && got != nil || tt.wantHunt != nil && got != tt.slot.Hunt {
				t.Errorf("PartyHunt = %p, want the slot's hunt %v", got, tt.wantHunt != nil)
			}
			if got := HuntReceiver(tt.w, tt.slot); got != tt.receiver {
				t.Errorf("HuntReceiver = %d, want %d", got, tt.receiver)
			}
		})
	}
}

// TestCarrying checks a stranded member the claims table carries makes the
// leader carrying.
func TestCarrying(t *testing.T) {
	claims := botclient.NewPartyClaims()
	cfg := &botclient.BrainConfig{PartyClaims: claims}
	led := partyWorld(t, selfID, mateA)
	if Carrying(led, &botclient.BrainConfig{}) {
		t.Error("Carrying with no claims table")
	}
	if Carrying(led, cfg) {
		t.Error("Carrying with nobody carried")
	}
	claims.Carry("alpha", true, 0)
	if !Carrying(led, cfg) {
		t.Error("no Carrying with a stranded member of the window")
	}
	if Carrying(partyWorld(t, 2, mateA), cfg) {
		t.Error("Carrying as a member")
	}
	if Carrying(partyWorld(t, selfID, mateB), cfg) {
		t.Error("Carrying with the stranded one outside the window")
	}
	claims.Carry("alpha", false, 0)
	if Carrying(led, cfg) {
		t.Error("Carrying after the claim ended")
	}
}

// TestCraftGiveFrom checks no hand-over open, and no partner, give nothing.
func TestCraftGiveFrom(t *testing.T) {
	w := newWorld(t)
	for _, cfg := range []*botclient.BrainConfig{{}, {Ground: botclient.NewGroundClaims()}} {
		if CraftGiveFrom(w, cfg, 0, t0) || CraftGiveFrom(w, cfg, 7, t0) {
			t.Errorf("CraftGiveFrom with no hand-over open (ground %v)", cfg.Ground != nil)
		}
	}
}

func TestDemandSettings(t *testing.T) {
	if got, want := DemandSettings(&botclient.BrainConfig{}), botclient.DefaultDemand(); got != want {
		t.Errorf("DemandSettings without a registry = %+v, want the defaults %+v", got, want)
	}
}
