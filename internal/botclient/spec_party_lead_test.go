package botclient_test

// The specs of leading a party: a lead bot's invitations, the places it
// keeps, its oustings and the handover of a join bot made leader, the party
// slot's set, clearing and answers, a player's join and invite me, and the
// command channel (docs/parties/leader.md, orders.md, players.md; D25-D29).
// The white-box tests of the same code stay beside it (party_lead_test.go,
// party_clear_test.go, party_command_test.go, party_players_test.go,
// channel_test.go).

import (
	"bytes"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/network/wireconst"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The members of a lead's party, besides the cast of the other party specs
// (Leader, Stranger).
const (
	plAbelID int32 = 0x100000b1
	plBethID int32 = 0x100000b2
	plCoraID int32 = 0x100000b3
)

// The loot rules an invitation carries (server party/party.go, wireconst).
const (
	plByTurn         = int32(wireconst.LootByTurn)
	plFindersKeepers = int32(wireconst.LootFindersKeepers)
)

// The system messages a lead bot reads (the server's SystemMessage ids, as
// network/party.go and party/party.go send them), and the two texts of the
// refusals no message id carries (network/party.go).
const (
	plMsgLeft           = 108
	plMsgWrongTarget    = 152
	plMsgOnlyLeader     = 154
	plMsgFull           = 155
	plMsgInParty        = 160
	plMsgWaiting        = 164
	plMsgNoSuchPlayer   = 185
	plMsgIgnored        = 619
	plMsgBlocksEveryone = 940
	plMsgS1             = 1987
	plMsgBusy           = 153
	plTextDetached      = "The player you tried to invite is in offline mode."
	plTextJailed        = "The player you tried to invite is currently jailed."
)

// plFrame is a frame the bot wrote: the rule that wrote it, when, its bytes,
// and the decoded packet, nil for a frame the suite has no decoder for (the
// oust, the leader change and the channel's member ask).
type plFrame struct {
	rule string
	at   time.Time
	raw  []byte
	pkt  botwire.ClientPacket
}

type plFrames []plFrame

// plPlay plays s on for d and returns every frame written.
func (s *spec) plPlay(d time.Duration) plFrames {
	s.t.Helper()
	var out plFrames
	for _, f := range s.played(d) {
		p, _ := botwire.DecodeClientPacket(f.Frame)
		out = append(out, plFrame{rule: f.Rule, at: f.At, raw: f.Frame, pkt: p})
	}
	return out
}

// invites are the party invitations among the frames.
func (fs plFrames) invites() plFrames {
	var out plFrames
	for _, f := range fs {
		if _, ok := f.pkt.(botwire.ClientRequestJoinParty); ok {
			out = append(out, f)
		}
	}
	return out
}

// invited are the names the invitations went to, in order.
func (fs plFrames) invited() []string {
	var out []string
	for _, f := range fs.invites() {
		out = append(out, f.pkt.(botwire.ClientRequestJoinParty).Target)
	}
	return out
}

// count is how many of the frames are the packet want.
func (fs plFrames) count(want botwire.ClientPacket) int {
	n := 0
	for _, f := range fs {
		if f.pkt == want {
			n++
		}
	}
	return n
}

// rulesOf are the rules of the frames that are the packet want.
func (fs plFrames) rulesOf(want botwire.ClientPacket) []string {
	var out []string
	for _, f := range fs {
		if f.pkt == want {
			out = append(out, f.rule)
		}
	}
	return out
}

// byRule is how many of the frames the rule wrote.
func (fs plFrames) byRule(rule string) int {
	n := 0
	for _, f := range fs {
		if f.rule == rule {
			n++
		}
	}
	return n
}

// countRaw is how many of the frames are exactly the bytes raw.
func (fs plFrames) countRaw(raw []byte) int {
	n := 0
	for _, f := range fs {
		if bytes.Equal(f.raw, raw) {
			n++
		}
	}
	return n
}

// tells are the whispers the frames carry, as "name: text".
func (fs plFrames) tells() []string {
	var out []string
	for _, f := range fs {
		if say, ok := f.pkt.(botwire.ClientSay2); ok && say.Channel == botwire.ChatTell {
			out = append(out, say.Target+": "+say.Text)
		}
	}
	return out
}

// plMate is a member of a party as its window lists it.
func plMate(id int32, name string) botclient.PartyMember {
	return botclient.PartyMember{ObjectID: id, Name: name, HP: 100, MaxHP: 100, MP: 100, MaxMP: 100, Level: 20}
}

// plOwn is the window of the party the bot leads, with members.
func plOwn(members ...botclient.PartyMember) botclient.PartySmallWindowAll {
	return botclient.PartySmallWindowAll{LeaderID: selfID, Loot: plByTurn, Members: members}
}

// plLead is a level 20 bot under the panel's lead order for the names arg.
func plLead(t *testing.T, arg string, tweak ...func(*botclient.BrainConfig)) *spec {
	t.Helper()
	cfg := specConfig()
	for _, f := range tweak {
		f(&cfg)
	}
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0))
	s.slot(botclient.CommandLead, arg)
	return s
}

// plTell is a whisper of the player name to the bot.
func plTell(id int32, name, text string) botclient.CreatureSay {
	return botclient.CreatureSay{ObjectID: id, Type: botclient.ChatTell, Name: name, Text: text}
}

// plNames are the names of the invitations, as a spec failure prints them.
func plWantNames(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("%s %q, want %q", what, got, want)
	}
}

// Features: party.
//
// A lead bot invites its listed members one at a time, each under the loot
// rule by turn, by the rule "party": the next goes out on the answer to the
// last, whether it was accepted or declined, and a member who accepted but
// whose window never came is asked again one InviteWait on, a member who
// declined one InviteRetry on.
func TestSpecPartyLeadInvitesOneAtATime(t *testing.T) {
	s := plLead(t, "Abel Beth")
	fs := s.plPlay(10 * time.Second)
	plWantNames(t, "invited", fs.invited(), "Abel")
	if first := fs.invites()[0]; first.rule != "party" || first.pkt != botwire.ClientPacket(botwire.ClientRequestJoinParty{Target: "Abel", Loot: plByTurn}) {
		t.Fatalf("first invitation = rule %q %#v, want rule party, Abel, by turn", first.rule, first.pkt)
	}
	// The server's answer to an accepted invitation, its window lost.
	answered := s.now
	s.feed(botclient.JoinParty{Response: 1})
	fs = s.plPlay(5 * time.Second)
	plWantNames(t, "invited on the answer", fs.invited(), "Beth")
	s.feed(botclient.JoinParty{Response: 0})
	if got := s.plPlay(10 * time.Second).invited(); len(got) != 0 {
		t.Fatalf("invited %q 15 s on, want nobody: Abel's wait and Beth's refusal run", got)
	}
	fs = s.plPlay(10 * time.Second)
	plWantNames(t, "invited when Abel's wait ended", fs.invited(), "Abel")
	if at := fs.invites()[0].at; at.Sub(answered) < 17*time.Second {
		t.Errorf("Abel asked again %s after his accepted answer, want 17 s or more", at.Sub(answered))
	}
}

// Features: party.
//
// An invitation the server never answers ends when its 15 s window and the
// bot's margin are over, and the member waits 30 s for the next: with two
// listed members the bot cycles, never two invitations in flight.
func TestSpecPartyLeadInviteTimesOut(t *testing.T) {
	s := plLead(t, "Abel Beth")
	inv := s.plPlay(90 * time.Second).invites()
	if len(inv) < 3 {
		t.Fatalf("%d invitations in 90 s, want at least 3", len(inv))
	}
	plWantNames(t, "the first three invitations", plFrames(inv[:3]).invited(), "Abel", "Beth", "Abel")
	if gap := inv[1].at.Sub(inv[0].at); gap < 17*time.Second {
		t.Errorf("the second invitation went %s after the first, want the 17 s wait out", gap)
	}
	if gap := inv[2].at.Sub(inv[0].at); gap < 47*time.Second {
		t.Errorf("Abel asked again %s after the first, want his wait and 30 s retry out", gap)
	}
}

// Features: party.
//
// Each refusal of the server ends the invitation in flight at once, so the
// next member is asked within seconds and not after the wait: a refusal that
// names no one (wrong target, only the leader invites, full, no such player),
// one that names the invitee (in a party, blocked, busy) and the two texts of
// a detached or jailed invitee. A refusal that names another player is not
// for this invitation.
func TestSpecPartyLeadInviteRefusals(t *testing.T) {
	msg := func(id int32, text string) botclient.SystemMessage {
		return botclient.SystemMessage{ID: id, Text: [2]string{text}}
	}
	for _, tc := range []struct {
		name    string
		m       botclient.SystemMessage
		release bool
	}{
		{"wrong target", msg(plMsgWrongTarget, ""), true},
		{"only the leader invites", msg(plMsgOnlyLeader, ""), true},
		{"party full", msg(plMsgFull, ""), true},
		{"no such player", msg(plMsgNoSuchPlayer, ""), true},
		{"invitee in a party", msg(plMsgInParty, "Abel"), true},
		{"another player in a party", msg(plMsgInParty, "Cora"), false},
		{"invitee ignores the bot", msg(plMsgIgnored, "Abel"), true},
		{"invitee blocks everyone", msg(plMsgBlocksEveryone, "Abel"), true},
		{"invitee busy", msg(plMsgBusy, "Abel"), true},
		{"another player busy", msg(plMsgBusy, "Cora"), false},
		{"invitee in offline mode", msg(plMsgS1, plTextDetached), true},
		{"invitee jailed", msg(plMsgS1, plTextJailed), true},
		{"another line of the same message", msg(plMsgS1, "Hello"), false},
		{"a message that is no refusal", msg(plMsgLeft+1, "Abel"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := plLead(t, "Abel Beth")
			plWantNames(t, "invited", s.plPlay(10*time.Second).invited(), "Abel")
			s.feed(tc.m)
			got := s.plPlay(5 * time.Second).invited()
			if tc.release {
				plWantNames(t, "invited after the refusal", got, "Beth")
			} else if len(got) != 0 {
				t.Fatalf("invited %q after a message of another player, want the invitation kept in flight", got)
			}
		})
	}
}

// Features: party.
//
// A refused member is asked again 30 s after the refusal, the others in the
// meantime.
func TestSpecPartyLeadRefusedWaitsToBeAskedAgain(t *testing.T) {
	s := plLead(t, "Abel")
	plWantNames(t, "invited", s.plPlay(10*time.Second).invited(), "Abel")
	refused := s.now
	s.feed(botclient.SystemMessage{ID: plMsgIgnored, Text: [2]string{"Abel"}})
	if got := s.plPlay(25 * time.Second).invited(); len(got) != 0 {
		t.Fatalf("invited %q within 25 s of a refusal, want nobody", got)
	}
	fs := s.plPlay(15 * time.Second)
	plWantNames(t, "invited after the retry", fs.invited(), "Abel")
	if gap := fs.invites()[0].at.Sub(refused); gap < 30*time.Second {
		t.Errorf("asked again %s after the refusal, want 30 s or more", gap)
	}
}

// Features: party.
//
// A member who declined the invitation in the server's answer is asked again
// 30 s after it, the InviteRetry, and not after the invitation's wait.
func TestSpecPartyLeadDeclinedWaitsToBeAskedAgain(t *testing.T) {
	s := plLead(t, "Abel")
	plWantNames(t, "invited", s.plPlay(10*time.Second).invited(), "Abel")
	declined := s.now
	s.feed(botclient.JoinParty{Response: 0})
	if got := s.plPlay(25 * time.Second).invited(); len(got) != 0 {
		t.Fatalf("invited %q within 25 s of a decline, want nobody", got)
	}
	fs := s.plPlay(15 * time.Second)
	plWantNames(t, "invited after the retry", fs.invited(), "Abel")
	if gap := fs.invites()[0].at.Sub(declined); gap < 30*time.Second {
		t.Errorf("asked again %s after the decline, want 30 s or more", gap)
	}
}

// Features: party.
//
// A 164 (the bot's own invitation window is still open) is not a refusal:
// nobody is asked for one InviteWait, then the same member again.
func TestSpecPartyLeadWaitsOutItsOpenWindow(t *testing.T) {
	s := plLead(t, "Abel Beth")
	plWantNames(t, "invited", s.plPlay(10*time.Second).invited(), "Abel")
	s.feed(botclient.SystemMessage{ID: plMsgWaiting})
	if got := s.plPlay(14 * time.Second).invited(); len(got) != 0 {
		t.Fatalf("invited %q within 14 s of a 164, want nobody", got)
	}
	plWantNames(t, "invited after the wait", s.plPlay(10*time.Second).invited(), "Abel")
}

// Features: party.
//
// A 164 on the invitation of a player who whispered join puts him back at the
// head of the queue: he is the next invited, after the wait, ahead of the
// listed members.
func TestSpecPartyLeadWaitsOutItsOpenWindowForAPlayer(t *testing.T) {
	s := plLead(t, "Abel")
	s.feed(plTell(strangerID, strangerName, "join"))
	plWantNames(t, "invited", s.plPlay(10*time.Second).invited(), strangerName)
	s.feed(botclient.SystemMessage{ID: plMsgWaiting})
	if got := s.plPlay(14 * time.Second).invited(); len(got) != 0 {
		t.Fatalf("invited %q within 14 s of a 164, want nobody", got)
	}
	plWantNames(t, "invited after the wait", s.plPlay(10*time.Second).invited(), strangerName)
}

// Features: party.
//
// Answers and messages that belong to no invitation of the bot's own change
// nothing: an answer with none in flight, a departure that names no one, a 164
// and a refusal out of turn.
func TestSpecPartyLeadIgnoresWhatIsNoAnswerToIt(t *testing.T) {
	s := plLead(t, "Abel")
	s.feed(botclient.JoinParty{Response: 0}, botclient.SystemMessage{ID: plMsgLeft}, botclient.SystemMessage{ID: plMsgWaiting},
		botclient.SystemMessage{ID: plMsgWrongTarget})
	plWantNames(t, "invited", s.plPlay(10*time.Second).invited(), "Abel")
}

// Features: party.
//
// The loot rule an invitation carries is the slot's: by turn, or finders
// keepers for a keepers lead (D27).
func TestSpecPartyLeadInviteLoot(t *testing.T) {
	for _, tc := range []struct {
		name    string
		keepers bool
		loot    int32
	}{{"by turn", false, plByTurn}, {"finders keepers", true, plFindersKeepers}} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSpec(t, specConfig())
			s.enter(me(0, 20, 0))
			if _, err := s.d.Bot().Command(botclient.Command{Kind: botclient.CommandLead, Arg: "Abel", Keepers: tc.keepers}); err != nil {
				t.Fatal(err)
			}
			if err := s.d.Mail(s.now); err != nil {
				t.Fatal(err)
			}
			s.want(10*time.Second, "party", botwire.ClientRequestJoinParty{Target: "Abel", Loot: tc.loot})
		})
	}
}

// Features: party.
//
// A listed name that is the bot's own, or a member already in the party, is
// never invited; the first of the others is.
func TestSpecPartyLeadSkipsItselfAndItsMembers(t *testing.T) {
	s := plLead(t, "bot1 Abel Beth")
	s.feed(plOwn(plMate(plAbelID, "Abel")))
	plWantNames(t, "invited", s.plPlay(10*time.Second).invited(), "Beth")
}

// Features: party.
//
// No invitation goes out once the party is full: with seven other members a
// place is free, with eight the bot invites nobody.
func TestSpecPartyLeadStopsWhenFull(t *testing.T) {
	for _, tc := range []struct {
		others int
		want   []string
	}{{7, []string{"Zed"}}, {8, nil}} {
		s := plLead(t, "Zed")
		var members []botclient.PartyMember
		for i := range tc.others {
			members = append(members, plMate(plAbelID+int32(i), "Mate"+string(rune('A'+i))))
		}
		s.feed(plOwn(members...))
		if got := s.plPlay(20 * time.Second).invited(); !slices.Equal(got, tc.want) {
			t.Errorf("%d other members: invited %q, want %q", tc.others, got, tc.want)
		}
	}
}

// Features: party.
//
// A member who leaves (message 108) or a party that disperses is not asked
// again for 30 s, and then is.
func TestSpecPartyLeadLeaversWaitToBeAskedAgain(t *testing.T) {
	t.Run("a member leaves", func(t *testing.T) {
		s := plLead(t, "Abel Beth")
		s.feed(plOwn(plMate(plAbelID, "Abel"), plMate(plBethID, "Beth")))
		s.feed(botclient.PartySmallWindowDelete{ObjectID: plAbelID, Name: "Abel"}, botclient.SystemMessage{ID: plMsgLeft, Text: [2]string{"Abel"}})
		if got := s.plPlay(25 * time.Second).invited(); len(got) != 0 {
			t.Fatalf("invited %q within 25 s of the departure, want nobody", got)
		}
		plWantNames(t, "invited after the retry", s.plPlay(15*time.Second).invited(), "Abel")
	})
	t.Run("the party disperses", func(t *testing.T) {
		s := plLead(t, "Abel Beth")
		s.feed(plOwn(plMate(plAbelID, "Abel"), plMate(plBethID, "Beth")))
		s.feed(botclient.PartySmallWindowDeleteAll{})
		if got := s.plPlay(25 * time.Second).invited(); len(got) != 0 {
			t.Fatalf("invited %q within 25 s of the dispersal, want nobody", got)
		}
		if got := s.plPlay(15 * time.Second).invited(); len(got) == 0 {
			t.Fatal("nobody invited 40 s after the dispersal")
		}
	})
}

// plPiaID and plQuinID are players who whisper to the bot, or who sit in its
// party: Quin has the lower object id, Pia the lower name.
const (
	plPiaID  int32 = 0x100000c2
	plQuinID int32 = 0x100000c1
)

// plFull is the window of a party the bot leads with n members besides it,
// none of them named in a lead order.
func plFull(n int) botclient.PartySmallWindowAll {
	var members []botclient.PartyMember
	for i := range n {
		members = append(members, plMate(plAbelID+0x100+int32(i), "Mate"+string(rune('A'+i))))
	}
	return plOwn(members...)
}

// Features: party.
//
// A player who whispers join to a lead bot with a free place is invited, asking
// no one, under the party's loot rule and ahead of the listed members; once he
// answers the listed members go on.
func TestSpecPartyLeadInvitesAPlayerWhoWhispersJoin(t *testing.T) {
	s := plLead(t, "Abel Beth")
	s.feed(plTell(strangerID, strangerName, "join"))
	fs := s.plPlay(10 * time.Second)
	plWantNames(t, "invited", fs.invited(), strangerName)
	if inv := fs.invites()[0]; inv.rule != "party" || inv.pkt != botwire.ClientPacket(botwire.ClientRequestJoinParty{Target: strangerName, Loot: plByTurn}) {
		t.Fatalf("invitation = rule %q %#v, want rule party, Stranger, by turn", inv.rule, inv.pkt)
	}
	if got := fs.tells(); len(got) != 0 {
		t.Fatalf("whispered %q to a player who is invited, want nothing", got)
	}
	s.feed(botclient.JoinParty{Response: 1}, botclient.PartySmallWindowAdd{LeaderID: selfID, Loot: plByTurn, Member: plMate(strangerID, strangerName)})
	plWantNames(t, "invited after the player", s.plPlay(5*time.Second).invited(), "Abel")
}

// Features: party.
//
// A player who whispers join to a lead bot whose places are all spoken for is
// answered "party is full" and not queued: a listed member's place stays his,
// and a place a queued player waits for is not offered twice.
func TestSpecPartyLeadJoinFull(t *testing.T) {
	t.Run("members and listed bots fill it", func(t *testing.T) {
		s := plLead(t, "Zed")
		s.feed(plFull(7))
		s.feed(plTell(strangerID, strangerName, "join"))
		fs := s.plPlay(10 * time.Second)
		if got := fs.tells(); !slices.Equal(got, []string{strangerName + ": party is full"}) {
			t.Fatalf("whispers %q, want the full party told", got)
		}
		plWantNames(t, "invited", fs.invited(), "Zed")
	})
	t.Run("a place a player invited waits on", func(t *testing.T) {
		s := plLead(t, "Zed")
		s.feed(plFull(6))
		s.feed(plTell(strangerID, strangerName, "join"))
		plWantNames(t, "invited", s.plPlay(5*time.Second).invited(), strangerName)
		s.feed(plTell(plPiaID, "Pia", "join"))
		if got := s.plPlay(5 * time.Second).tells(); !slices.Equal(got, []string{"Pia: party is full"}) {
			t.Fatalf("whispers %q, want the second player told the party is full", got)
		}
	})
	t.Run("a place a queued player waits for", func(t *testing.T) {
		s := plLead(t, "Zed")
		s.feed(plFull(6))
		s.feed(plTell(strangerID, strangerName, "join"), plTell(plPiaID, "Pia", "join"))
		fs := s.plPlay(10 * time.Second)
		if got := fs.tells(); !slices.Equal(got, []string{"Pia: party is full"}) {
			t.Fatalf("whispers %q, want only the second player told the party is full", got)
		}
		plWantNames(t, "invited", fs.invited(), strangerName)
	})
}

// Features: party.
//
// A join member answers a player's join with "ask <leader>", by the rule
// "command", and each sender is answered once per 30 s; a name that carries
// the bots' marker gets no reply, and no more than JoinReplies go out in the
// hour whoever sends.
func TestSpecPartyJoinMemberAsksTheLeader(t *testing.T) {
	member := func(t *testing.T, tweak ...func(*botclient.BrainConfig)) *spec {
		t.Helper()
		cfg := specConfig()
		for _, f := range tweak {
			f(&cfg)
		}
		s := newSpec(t, cfg)
		s.enter(me(0, 20, 0), leader)
		s.slot(botclient.CommandJoin, leaderName)
		s.feed(joinedBy)
		return s
	}
	t.Run("answered once per sender", func(t *testing.T) {
		s := member(t)
		s.feed(plTell(strangerID, strangerName, "join"))
		s.want(10*time.Second, "command", botwire.ClientSay2{Target: strangerName, Text: "ask Leader", Channel: botwire.ChatTell})
		s.feed(plTell(strangerID, strangerName, "join"))
		if got := s.plPlay(20 * time.Second).tells(); len(got) != 0 {
			t.Fatalf("whispers %q to a sender answered 20 s ago, want none", got)
		}
		s.plPlay(15 * time.Second)
		s.feed(plTell(strangerID, strangerName, "join"))
		if got := s.plPlay(10 * time.Second).tells(); !slices.Equal(got, []string{strangerName + ": ask Leader"}) {
			t.Fatalf("whispers %q 35 s on, want the answer again", got)
		}
	})
	t.Run("not to a bot's name", func(t *testing.T) {
		s := member(t)
		s.feed(plTell(plPiaID, "PiaBot", "join"))
		if got := s.plPlay(10 * time.Second).tells(); len(got) != 0 {
			t.Fatalf("whispers %q to a name with the marker, want none", got)
		}
	})
	t.Run("capped by the hour", func(t *testing.T) {
		s := member(t, func(cfg *botclient.BrainConfig) { cfg.Persona.Lead.JoinReplies = 2 })
		var told []string
		for i, name := range []string{"Pia", "Quin", "Rhea"} {
			s.feed(plTell(plPiaID+int32(i), name, "join"))
			told = append(told, s.plPlay(10*time.Second).tells()...)
		}
		if want := []string{"Pia: ask Leader", "Quin: ask Leader"}; !slices.Equal(told, want) {
			t.Fatalf("whispers %q, want %q: the third is over the cap of 2", told, want)
		}
	})
	t.Run("a bot with no party order takes it as chat", func(t *testing.T) {
		s := newSpec(t, specConfig())
		s.enter(me(0, 20, 0))
		s.feed(plTell(strangerID, strangerName, "join"))
		fs := s.plPlay(30 * time.Second)
		for _, text := range fs.tells() {
			if text == strangerName+": party is full" || text == strangerName+": ask Leader" {
				t.Fatalf("answered %q, want a bot with no slot to answer no join", text)
			}
		}
		if got := fs.invited(); len(got) != 0 {
			t.Fatalf("invited %q, want nobody", got)
		}
	})
}

// Features: party.
//
// A lead bot expels, by the rule "party", a bot it once listed and its order
// no longer does, one expulsion until the window drops the member; a player it
// never listed and a member the order still lists stay.
func TestSpecPartyLeadOustsADroppedMember(t *testing.T) {
	s := plLead(t, "Abel Beth")
	s.feed(plOwn(plMate(plAbelID, "Abel"), plMate(plBethID, "Beth"), plMate(plPiaID, "Pia")))
	s.slot(botclient.CommandLead, "Abel")
	fs := s.plPlay(20 * time.Second)
	if n := fs.countRaw(botwire.EncodeRequestOustPartyMember("Beth")); n != 1 {
		t.Fatalf("%d expulsions of Beth in 20 s, want 1", n)
	}
	for _, f := range fs {
		if bytes.Equal(f.raw, botwire.EncodeRequestOustPartyMember("Beth")) && f.rule != "party" {
			t.Errorf("Beth expelled by rule %q, want party", f.rule)
		}
	}
	for _, name := range []string{"Abel", "Pia"} {
		if n := fs.countRaw(botwire.EncodeRequestOustPartyMember(name)); n != 0 {
			t.Errorf("%d expulsions of %s, want none", n, name)
		}
	}
	// The window drops her, and she comes back: she is expelled again.
	s.feed(botclient.PartySmallWindowDelete{ObjectID: plBethID, Name: "Beth"},
		botclient.PartySmallWindowAdd{LeaderID: selfID, Loot: plByTurn, Member: plMate(plBethID, "Beth")})
	if n := s.plPlay(20 * time.Second).countRaw(botwire.EncodeRequestOustPartyMember("Beth")); n != 1 {
		t.Fatalf("%d expulsions of Beth after she rejoined, want 1", n)
	}
}

// plHandedOver is a bot under join Leader Beth in Leader's party whom the server
// made leader when Leader left, the party Beth and the players who sit in it.
func plHandedOver(t *testing.T, tweak func(*botclient.BrainConfig), players ...botclient.PartyMember) *spec {
	t.Helper()
	cfg := specConfig()
	if tweak != nil {
		tweak(&cfg)
	}
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), leader)
	s.slot(botclient.CommandJoin, leaderName+" Beth")
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	s.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: append([]botclient.PartyMember{leaderRow, plMate(plBethID, "Beth")}, players...)})
	s.feed(botclient.PartySmallWindowDeleteAll{}, plOwn(append([]botclient.PartyMember{plMate(plBethID, "Beth")}, players...)...))
	return s
}

// Features: party.
//
// A join bot the server made leader, with every other member a bot its order
// names, withdraws at once and the party disperses.
func TestSpecPartyJoinLeaderOfBotsWithdraws(t *testing.T) {
	s := plHandedOver(t, nil)
	fs := s.plPlay(10 * time.Second)
	if got := fs.rulesOf(botwire.ClientRequestWithdrawParty{}); !slices.Equal(got, []string{"party"}) {
		t.Fatalf("withdrawals by rules %q, want one, by rule party", got)
	}
	if n := fs.countRaw(botwire.EncodeRequestChangePartyLeader("Beth")); n != 0 {
		t.Fatalf("handed the party to Beth %d times, want never: a bot of the order is not a player", n)
	}
}

// Features: party.
//
// A join bot the server made leader hands the party to the players in it, the
// lowest object id first, one each HandoverWait and back to the first after
// the last, and withdraws when HandoverFor is over; a bot of its order is
// never asked.
func TestSpecPartyJoinLeaderHandsOverToPlayers(t *testing.T) {
	s := plHandedOver(t, func(cfg *botclient.BrainConfig) {
		cfg.Persona.Lead.HandoverWait, cfg.Persona.Lead.HandoverFor = 4*time.Second, 20*time.Second
	}, plMate(plPiaID, "Pia"), plMate(plQuinID, "Quin"))
	fs := s.plPlay(40 * time.Second)
	var asked []string
	var firstAt, lastAt time.Time
	for _, f := range fs {
		for _, name := range []string{"Quin", "Pia", "Beth"} {
			if bytes.Equal(f.raw, botwire.EncodeRequestChangePartyLeader(name)) {
				if f.rule != "party" {
					t.Errorf("%s asked by rule %q, want party", name, f.rule)
				}
				if asked == nil {
					firstAt = f.at
				} else if gap := f.at.Sub(lastAt); gap < 4*time.Second {
					t.Errorf("%s asked %s after the last ask, want HandoverWait (4 s) or more", name, gap)
				}
				asked, lastAt = append(asked, name), f.at
			}
		}
	}
	if len(asked) < 4 || !slices.Equal(asked[:4], []string{"Quin", "Pia", "Quin", "Pia"}) || slices.Contains(asked, "Beth") {
		t.Fatalf("asked %q, want the players by object id in turn, never Beth", asked)
	}
	var left time.Time
	for _, f := range fs {
		if f.pkt == botwire.ClientPacket(botwire.ClientRequestWithdrawParty{}) {
			left = f.at
		}
	}
	if left.IsZero() || left.Sub(firstAt) < 20*time.Second || left.Before(lastAt) {
		t.Fatalf("withdrew at %v, first asked at %v, last at %v, want it 20 s after the first, past the last ask", left, firstAt, lastAt)
	}
	if got := fs.rulesOf(botwire.ClientRequestWithdrawParty{}); !slices.Equal(got, []string{"party"}) {
		t.Errorf("withdrawals by rules %q, want one, by rule party", got)
	}
}

// Features: party.
//
// A bot whose party's leadership passed to a player with no invitation of its
// own to answer asks its persona about the new leader, as an invitation would:
// it stays when the persona accepts, withdraws when it does not, and either way
// its party order is over, told "left".
func TestSpecPartyHandoverToAPlayer(t *testing.T) {
	for _, tc := range []struct {
		name     string
		accept   bool
		withdraw bool
	}{{"accepted", true, false}, {"declined", false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			s := plHandedOver(t, func(cfg *botclient.BrainConfig) {
				cfg.Persona.JoinParty = func(*botclient.World, string, time.Time) bool { return tc.accept }
			}, plMate(plPiaID, "Pia"))
			// The player took the party: the window of a party Pia leads.
			s.feed(botclient.PartySmallWindowDeleteAll{},
				botclient.PartySmallWindowAll{LeaderID: plPiaID, Members: []botclient.PartyMember{plMate(plPiaID, "Pia"), plMate(plBethID, "Beth")}})
			fs := s.plPlay(10 * time.Second)
			want := []string(nil)
			if tc.withdraw {
				want = []string{"command"}
			}
			if got := fs.rulesOf(botwire.ClientRequestWithdrawParty{}); !slices.Equal(got, want) {
				t.Errorf("withdrawals by rules %q, want %q", got, want)
			}
			st := s.d.Bot().Status()
			if st.Party != "" || st.PartyLeft != "left" {
				t.Errorf("status party %q left %q, want the order cleared and told left", st.Party, st.PartyLeft)
			}
		})
	}
}

// plJoined is a bot under the order join Leader Beth that took Leader's
// invitation and sits in his party, with the players in it.
func plJoined(t *testing.T, cfg botclient.BrainConfig, players ...botclient.PartyMember) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), leader)
	s.slot(botclient.CommandJoin, leaderName+" Beth")
	s.wantsAnswer(leaderName, true)
	s.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: append([]botclient.PartyMember{leaderRow, plMate(plBethID, "Beth")}, players...)})
	return s
}

// command answers the panel's command c to s: the error it was refused with,
// or the one the brain answers on the next mail.
func (s *spec) command(c botclient.Command) error {
	s.t.Helper()
	answer, err := s.d.Bot().Command(c)
	if err != nil {
		return err
	}
	if err := s.d.Mail(s.now); err != nil {
		s.t.Fatal(err)
	}
	return <-answer
}

// Features: party.
//
// A party order is a lead or a join of one to eight single names; anything
// else is refused as a bad command, a keepers or hunt lead only on a lead and
// a non-hitter only on a lead or a join. An accepted order shows in the status.
func TestSpecPartySlotOrders(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cmd    botclient.Command
		status string // "" for refused
	}{
		{"lead", botclient.Command{Kind: botclient.CommandLead, Arg: "Abel Beth"}, "lead Abel Beth"},
		{"join", botclient.Command{Kind: botclient.CommandJoin, Arg: "Leader Abel"}, "join Leader Abel"},
		{"eight names", botclient.Command{Kind: botclient.CommandLead, Arg: "A1 A2 A3 A4 A5 A6 A7 A8"}, "lead A1 A2 A3 A4 A5 A6 A7 A8"},
		{"keepers lead", botclient.Command{Kind: botclient.CommandLead, Arg: "Abel", Keepers: true}, "lead Abel"},
		{"non-hitter join", botclient.Command{Kind: botclient.CommandJoin, Arg: "Leader", NonHitter: true}, "join Leader"},
		{"no names", botclient.Command{Kind: botclient.CommandLead}, ""},
		{"nine names", botclient.Command{Kind: botclient.CommandLead, Arg: "A1 A2 A3 A4 A5 A6 A7 A8 A9"}, ""},
		{"a name twice", botclient.Command{Kind: botclient.CommandLead, Arg: "Abel abel"}, ""},
		{"a bad character", botclient.Command{Kind: botclient.CommandJoin, Arg: "Ab-el"}, ""},
		{"a name too long", botclient.Command{Kind: botclient.CommandLead, Arg: "Abcdefghijklmnopq"}, ""},
		{"two spaces", botclient.Command{Kind: botclient.CommandLead, Arg: "Abel  Beth"}, ""},
		{"keepers join", botclient.Command{Kind: botclient.CommandJoin, Arg: "Leader", Keepers: true}, ""},
		{"non-hitter follow", botclient.Command{Kind: botclient.CommandFollow, Arg: "Leader", NonHitter: true}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSpec(t, specConfig())
			s.enter(me(0, 20, 0), leader)
			err := s.command(tc.cmd)
			if tc.status == "" {
				if !errors.Is(err, botclient.ErrBadCommand) {
					t.Fatalf("answered %v, want a bad command", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			s.plPlay(10 * time.Second)
			if got := s.d.Bot().Status().Party; got != tc.status {
				t.Fatalf("status party %q, want %q", got, tc.status)
			}
		})
	}
}

// Features: party.
//
// A party order replaces the panel's standing order, and a lead order never
// invites the players who whispered join to a party its order no longer
// leads: the queue goes with the order it was for (plan section 6, never
// unasked).
func TestSpecPartySlotReplacesTheStandingOrder(t *testing.T) {
	t.Run("a standing order", func(t *testing.T) {
		cfg := specConfig()
		cfg.Nav = botclient.FixtureNav(t)
		s := newSpec(t, cfg)
		s.enter(me(0, 20, 0), leader)
		if err := s.command(botclient.Command{Kind: botclient.CommandFollow, Arg: leaderName}); err != nil {
			t.Fatal(err)
		}
		s.plPlay(10 * time.Second)
		if got := s.d.Bot().Status().Order.Kind; got != botclient.CommandFollow {
			t.Fatalf("standing order %v, want follow", got)
		}
		// The control: under the follow order the bot walks after its leader.
		s.feed(botclient.MoveToLocation{ObjectID: leaderID, Origin: leader.Pos, Dest: botclient.Point{X: 1500}})
		if n := s.plPlay(10 * time.Second).byRule("follow"); n == 0 {
			t.Fatal("no walk of rule follow after the leader under the follow order, want one")
		}
		if err := s.command(botclient.Command{Kind: botclient.CommandLead, Arg: "Abel"}); err != nil {
			t.Fatal(err)
		}
		s.plPlay(10 * time.Second)
		if st := s.d.Bot().Status(); st.Order.Kind != 0 || st.Party != "lead Abel" {
			t.Fatalf("status order %v party %q, want the standing order gone and the lead set", st.Order, st.Party)
		}
		// The order is gone in the session too: the leader walks off and the bot stays.
		s.feed(botclient.MoveToLocation{ObjectID: leaderID, Origin: leader.Pos, Dest: botclient.Point{X: 3000}})
		if n := s.plPlay(10 * time.Second).byRule("follow"); n != 0 {
			t.Fatalf("%d walks of rule follow under the lead order, want none", n)
		}
	})
	t.Run("the join queue of a cleared lead", func(t *testing.T) {
		s := plLead(t, "Abel")
		s.feed(plTell(strangerID, strangerName, "join"))
		if err := s.command(botclient.Command{Kind: botclient.CommandUnparty}); err != nil {
			t.Fatal(err)
		}
		s.slot(botclient.CommandLead, "Beth")
		plWantNames(t, "invited", s.plPlay(10*time.Second).invited(), "Beth")
	})
}

// Features: party.
//
// An unparty clears the party order and withdraws only from the bot party the
// order named: the party a lead leads, or the leader's a join named; never a
// player's party, and with no order nothing.
func TestSpecPartyUnparty(t *testing.T) {
	unparty := botclient.Command{Kind: botclient.CommandUnparty}
	t.Run("a lead's own party", func(t *testing.T) {
		s := plLead(t, "Abel")
		s.feed(plOwn(plMate(plAbelID, "Abel")))
		s.plPlay(10 * time.Second)
		if err := s.command(unparty); err != nil {
			t.Fatal(err)
		}
		fs := s.plPlay(10 * time.Second)
		if got := fs.rulesOf(botwire.ClientRequestWithdrawParty{}); !slices.Equal(got, []string{"command"}) {
			t.Fatalf("withdrawals by rules %q, want one, by rule command", got)
		}
		if st := s.d.Bot().Status(); st.Party != "" || st.PartyLeft != "" {
			t.Fatalf("status party %q left %q, want both empty after an unparty", st.Party, st.PartyLeft)
		}
	})
	t.Run("the named leader's party", func(t *testing.T) {
		s := plJoined(t, specConfig())
		if err := s.command(unparty); err != nil {
			t.Fatal(err)
		}
		if got := s.plPlay(10 * time.Second).rulesOf(botwire.ClientRequestWithdrawParty{}); !slices.Equal(got, []string{"command"}) {
			t.Fatalf("withdrawals by rules %q, want one, by rule command", got)
		}
	})
	t.Run("a player's party", func(t *testing.T) {
		s := newSpec(t, specConfig())
		s.enter(me(0, 20, 0), leader)
		s.wantsAnswer(leaderName, true)
		s.feed(joinedBy)
		s.slot(botclient.CommandJoin, "Beth")
		if err := s.command(unparty); err != nil {
			t.Fatal(err)
		}
		if got := s.plPlay(10 * time.Second).rulesOf(botwire.ClientRequestWithdrawParty{}); got != nil {
			t.Fatalf("withdrawals by rules %q from a player's party, want none", got)
		}
	})
	t.Run("no order", func(t *testing.T) {
		s := newSpec(t, specConfig())
		s.enter(me(0, 20, 0), leader)
		s.wantsAnswer(leaderName, true)
		s.feed(joinedBy)
		if err := s.command(unparty); err != nil {
			t.Fatal(err)
		}
		if got := s.plPlay(10 * time.Second).rulesOf(botwire.ClientRequestWithdrawParty{}); got != nil {
			t.Fatalf("withdrawals by rules %q with no order, want none", got)
		}
	})
}

// Features: party.
//
// While a GM's whispered order holds the bot, a lead or a join is refused as
// held; a panel order lifts it.
func TestSpecPartySlotRefusedWhileWhispered(t *testing.T) {
	const gm int32 = 0x10000009
	cfg := specConfig()
	cfg.Authority = botclient.NewAuthority(botclient.AuthorityConfig{Commanders: []int32{gm}, Clock: botclient.NewFakeClock(specStart)})
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), botclient.CharInfo{ObjectID: gm, Name: "GM", Pos: botclient.Point{X: 50}})
	s.feed(plTell(gm, "GM", "stay"))
	s.plPlay(10 * time.Second)
	if !s.d.Bot().Status().Whispered {
		t.Fatal("a GM's whispered stay does not hold the session")
	}
	for _, kind := range []botclient.CommandKind{botclient.CommandLead, botclient.CommandJoin} {
		if err := s.command(botclient.Command{Kind: kind, Arg: "Abel"}); !errors.Is(err, botclient.ErrWhispered) {
			t.Errorf("%v answered %v, want held by a whispered order", kind, err)
		}
	}
	if err := s.command(botclient.Command{Kind: botclient.CommandStay}); err != nil {
		t.Fatal(err)
	}
	if err := s.command(botclient.Command{Kind: botclient.CommandLead, Arg: "Abel"}); err != nil {
		t.Errorf("a lead after a panel order answered %v, want accepted", err)
	}
}

// Features: party.
//
// A party that a player leads ends the order of a bot that joined it, whoever
// leads: the order is gone, told "left", the bot stays in the player's party
// and, as a lead, invites nobody after it. A leader change within the order's
// names keeps the order.
func TestSpecPartySlotEndsInAPlayersParty(t *testing.T) {
	t.Run("a lead takes a stranger's invitation", func(t *testing.T) {
		s := plLead(t, "Abel Beth")
		s.feed(botclient.AskJoinParty{Requester: strangerName})
		s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
		s.feed(botclient.PartySmallWindowAll{LeaderID: strangerID, Members: []botclient.PartyMember{{ObjectID: strangerID, Name: strangerName, HP: 100, MaxHP: 100, Level: 20}}})
		fs := s.plPlay(40 * time.Second)
		if n := fs.count(botwire.ClientRequestWithdrawParty{}); n != 0 {
			t.Errorf("%d withdrawals from the stranger's party, want none", n)
		}
		if got := fs.invited(); len(got) > 0 {
			t.Errorf("invited %q after joining the stranger's party, want nobody more", got)
		}
		if st := s.d.Bot().Status(); st.Party != "" || st.PartyLeft != "left" {
			t.Errorf("status party %q left %q, want the order gone, told left", st.Party, st.PartyLeft)
		}
	})
	t.Run("a join under a leader its order does not name", func(t *testing.T) {
		s := plJoined(t, specConfig(), plMate(plPiaID, "Pia"))
		s.feed(botclient.PartySmallWindowDeleteAll{},
			botclient.PartySmallWindowAll{LeaderID: plPiaID, Members: []botclient.PartyMember{plMate(plPiaID, "Pia"), leaderRow}})
		s.plPlay(10 * time.Second)
		if st := s.d.Bot().Status(); st.Party != "" || st.PartyLeft != "left" {
			t.Errorf("status party %q left %q, want the order gone, told left", st.Party, st.PartyLeft)
		}
	})
	t.Run("a join whose leader changes to a member of its order", func(t *testing.T) {
		s := plJoined(t, specConfig())
		s.feed(botclient.PartySmallWindowDeleteAll{},
			botclient.PartySmallWindowAll{LeaderID: plBethID, Members: []botclient.PartyMember{plMate(plBethID, "Beth"), leaderRow}})
		fs := s.plPlay(10 * time.Second)
		if st := s.d.Bot().Status(); st.Party != "join Leader Beth" || st.PartyLeft != "" {
			t.Errorf("status party %q left %q, want the order kept", st.Party, st.PartyLeft)
		}
		if n := fs.count(botwire.ClientRequestWithdrawParty{}); n != 0 {
			t.Errorf("%d withdrawals, want none", n)
		}
	})
}

// Features: party.
//
// A GM's leave or follow ends the order of a bot in its bot party: the bot
// withdraws, by the rule "command", before it does anything else, and the
// order is told "left".
func TestSpecPartyGMOrderClearsTheSlot(t *testing.T) {
	const gm int32 = 0x10000009
	for _, text := range []string{"leave", "follow"} {
		t.Run(text, func(t *testing.T) {
			cfg := specConfig()
			cfg.Authority = botclient.NewAuthority(botclient.AuthorityConfig{Commanders: []int32{gm}, Clock: botclient.NewFakeClock(specStart)})
			s := plJoined(t, cfg)
			s.feed(botclient.CharInfo{ObjectID: gm, Name: "GM", Pos: botclient.Point{X: 50}}, plTell(gm, "GM", text))
			rule, p := s.next(10 * time.Second)
			if rule != "command" || p != botwire.ClientPacket(botwire.ClientRequestWithdrawParty{}) {
				t.Fatalf("first frame = rule %q %#v, want the withdrawal of rule command", rule, p)
			}
			s.plPlay(10 * time.Second)
			if st := s.d.Bot().Status(); st.Party != "" || st.PartyLeft != "left" {
				t.Errorf("status party %q left %q, want the order gone, told left", st.Party, st.PartyLeft)
			}
		})
	}
}

// Features: party.
//
// A join order answers its named leader's invitation ahead of the persona, and
// a leader that a join of this run named is declined by any later order, the
// persona's say or not; a leader no order named is the persona's.
func TestSpecPartySlotAnswersInvitations(t *testing.T) {
	t.Run("ahead of a persona that declines", func(t *testing.T) {
		cfg := specConfig()
		// A persona that takes Stranger's invitation and no other.
		cfg.Persona.JoinParty = func(_ *botclient.World, requester string, _ time.Time) bool { return requester == strangerName }
		s := newSpec(t, cfg)
		s.enter(me(0, 20, 0), leader)
		s.wantsAnswer(leaderName, false)
		s.slot(botclient.CommandJoin, leaderName)
		s.wantsAnswer(leaderName, true)
		s.wantsAnswer(strangerName, true)
		s.wantsAnswer("Rhea", false)
	})
	t.Run("a named leader is declined by a later order", func(t *testing.T) {
		s := newSpec(t, specConfig())
		s.enter(me(0, 20, 0), leader)
		s.wantsAnswer(leaderName, true)
		s.slot(botclient.CommandJoin, leaderName)
		s.slot(botclient.CommandLead, "Abel")
		s.wantsAnswer(leaderName, false)
		s.wantsAnswer(strangerName, true)
	})
}

// Features: party.
//
// A player's invite me is obeyed only by a Support member of its bot party,
// in a process with a claim table: it withdraws, by the rule "command", and
// whispers invite me back, except to a name that carries the bots' marker. A
// bot of another role, a lead, a bot with no party order and a bot of a
// process with no claim table ignore it.
func TestSpecPartyInviteMeOnlyByASupportMember(t *testing.T) {
	for _, tc := range []struct {
		name     string
		role     botclient.Role
		slot     botclient.CommandKind // 0: no order
		claims   bool
		from     string
		withdraw bool
		whisper  bool
	}{
		{"a support member", botclient.RoleSupport, botclient.CommandJoin, true, strangerName, true, true},
		{"the player's name carries the marker", botclient.RoleSupport, botclient.CommandJoin, true, "StrangerBot", true, false},
		{"another role", botclient.RoleDamage, botclient.CommandJoin, true, strangerName, false, false},
		{"a lead", botclient.RoleSupport, botclient.CommandLead, true, strangerName, false, false},
		{"no order", botclient.RoleSupport, 0, true, strangerName, false, false},
		{"no claim table", botclient.RoleSupport, botclient.CommandJoin, false, strangerName, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Persona.Role = tc.role
			if tc.claims {
				botclient.NewPartyClaims().Apply(&cfg)
			}
			s := newSpec(t, cfg)
			s.enter(me(0, 20, 0), leader)
			switch tc.slot {
			case botclient.CommandJoin:
				s.slot(tc.slot, leaderName)
				s.wantsAnswer(leaderName, true)
				s.feed(joinedBy)
			case botclient.CommandLead:
				s.slot(tc.slot, "Abel")
				s.feed(plOwn(plMate(plAbelID, "Abel")))
			default:
				s.wantsAnswer(leaderName, true)
				s.feed(joinedBy)
			}
			s.feed(plTell(strangerID, tc.from, "invite me"))
			fs := s.plPlay(10 * time.Second)
			want := []string(nil)
			if tc.withdraw {
				want = []string{"command"}
			}
			if got := fs.rulesOf(botwire.ClientRequestWithdrawParty{}); !slices.Equal(got, want) {
				t.Errorf("withdrawals by rules %q, want %q", got, want)
			}
			whispered := slices.Contains(fs.tells(), tc.from+": invite me")
			if whispered != tc.whisper {
				t.Errorf("whispered invite me back = %v, want %v (whispers %q)", whispered, tc.whisper, fs.tells())
			}
			if tc.withdraw {
				if st := s.d.Bot().Status(); st.Party != "" || st.PartyLeft != "left" {
					t.Errorf("status party %q left %q, want the order gone, told left", st.Party, st.PartyLeft)
				}
			}
		})
	}
}

// plOverview is the overview of a channel with the bot's own party, led by the
// bot, and the parties of the leaders.
func plOverview(count int32, leaders ...botclient.ChannelPartyRow) botclient.ExMultiPartyCommandChannelInfo {
	rows := append([]botclient.ChannelPartyRow{{LeaderName: "bot1", LeaderID: selfID, Count: 2}}, leaders...)
	return botclient.ExMultiPartyCommandChannelInfo{LeaderName: "bot1", Count: count, Parties: rows}
}

// plChannel is a bot that leads a party of one that a channel was opened for.
func plChannel(t *testing.T) *spec {
	t.Helper()
	s := newSpec(t, specConfig())
	s.enter(me(0, 20, 0))
	s.feed(plOwn(plMate(plAbelID, "Abel")), botclient.ExOpenMPCC{})
	return s
}

var plOverviewAsk = botwire.ClientRequestUserCommand{ID: 97}

// Features: party.
//
// A bot in a command channel asks for the overview, by the rule "channel",
// asks again 15 s on if none came, then asks for the member list of each other
// party, the lowest leader id first and one a second, never its own party's.
func TestSpecPartyChannelAsksForTheOverviewAndLists(t *testing.T) {
	s := plChannel(t)
	fs := s.plPlay(10 * time.Second)
	if n := fs.count(plOverviewAsk); n != 1 {
		t.Fatalf("%d overview asks in 10 s, want 1", n)
	}
	for _, f := range fs {
		if f.pkt == botwire.ClientPacket(plOverviewAsk) && f.rule != "channel" {
			t.Errorf("overview asked by rule %q, want channel", f.rule)
		}
	}
	if n := s.plPlay(10 * time.Second).count(plOverviewAsk); n != 1 {
		t.Fatalf("%d overview asks 10 to 20 s on, want the retry once", n)
	}
	s.feed(plOverview(6, botclient.ChannelPartyRow{LeaderName: "Cora", LeaderID: plCoraID, Count: 3}, botclient.ChannelPartyRow{LeaderName: "Beth", LeaderID: plBethID, Count: 1}))
	fs = s.plPlay(5 * time.Second)
	var asks []plFrame
	for _, f := range fs {
		if f.pkt == nil {
			asks = append(asks, f)
		}
	}
	if len(asks) != 2 || !bytes.Equal(asks[0].raw, botwire.EncodeRequestExMPCCShowPartyMembersInfo(plBethID)) ||
		!bytes.Equal(asks[1].raw, botwire.EncodeRequestExMPCCShowPartyMembersInfo(plCoraID)) {
		t.Fatalf("asks %v, want the lists of Beth and then Cora, none of the bot's own party", asks)
	}
	if gap := asks[1].at.Sub(asks[0].at); gap < time.Second || asks[0].rule != "channel" || asks[1].rule != "channel" {
		t.Errorf("asks of rules %q and %q %s apart, want rule channel and a second or more", asks[0].rule, asks[1].rule, gap)
	}
	if n := fs.count(plOverviewAsk); n != 0 {
		t.Errorf("%d overview asks after the overview, want none", n)
	}
}

// Features: party.
//
// A member list nobody answered is asked for again after 15 s, and once every
// list is in the bot asks no more.
func TestSpecPartyChannelRetriesAnUnansweredList(t *testing.T) {
	s := plChannel(t)
	s.feed(plOverview(4, botclient.ChannelPartyRow{LeaderName: "Beth", LeaderID: plBethID, Count: 2}))
	ask := botwire.EncodeRequestExMPCCShowPartyMembersInfo(plBethID)
	first := s.plPlay(10 * time.Second)
	if n := first.countRaw(ask); n != 1 {
		t.Fatalf("%d asks for Beth's list in 10 s, want 1", n)
	}
	if n := s.plPlay(20 * time.Second).countRaw(ask); n != 1 {
		t.Fatalf("%d asks for Beth's list 10 to 30 s on, want the retry once", n)
	}
	s.feed(botclient.ExMPCCShowPartyMemberInfo{Members: []botclient.ChannelMember{{ObjectID: plBethID}, {ObjectID: plCoraID}}})
	// The overview again, of the same party: its list is kept.
	s.feed(plOverview(4, botclient.ChannelPartyRow{LeaderName: "Beth", LeaderID: plBethID, Count: 2}))
	for _, f := range s.plPlay(5 * time.Minute) {
		if f.rule == "channel" {
			t.Fatalf("asked %x after every list was in, want nothing", f.raw)
		}
	}
}

// Features: party.
//
// The channel's own news keeps the asks right: a party that left is not asked
// for, a new one is, and a closed channel is asked about no more.
func TestSpecPartyChannelFollowsItsNews(t *testing.T) {
	list := botwire.EncodeRequestExMPCCShowPartyMembersInfo
	s := plChannel(t)
	s.feed(plOverview(5,
		botclient.ChannelPartyRow{LeaderName: "Beth", LeaderID: plBethID, Count: 1},
		botclient.ChannelPartyRow{LeaderName: "Cora", LeaderID: plCoraID, Count: 1}),
		botclient.ExMPCCPartyInfoUpdate{LeaderID: plCoraID, LeaderName: "Cora"})
	fs := s.plPlay(10 * time.Second)
	if fs.countRaw(list(plBethID)) != 1 || fs.countRaw(list(plCoraID)) != 0 {
		t.Fatalf("asked for lists %v, want Beth's alone: Cora's party left", fs)
	}
	s.feed(botclient.ExMPCCShowPartyMemberInfo{Members: []botclient.ChannelMember{{ObjectID: plBethID}}},
		botclient.ExMPCCPartyInfoUpdate{LeaderID: plCoraID, LeaderName: "Cora", Count: 2, Added: true})
	if n := s.plPlay(10 * time.Second).countRaw(list(plCoraID)); n != 1 {
		t.Fatalf("%d asks for the list of the party that joined, want 1", n)
	}
	s.feed(botclient.ExCloseMPCC{})
	for _, f := range s.plPlay(2 * time.Minute) {
		if f.rule == "channel" {
			t.Fatalf("asked %x after the channel closed, want nothing", f.raw)
		}
	}
}

// Features: party.
//
// The news of a channel the bot is not in, which the server never sends, is
// not taken up: the bot asks for nothing.
func TestSpecPartyChannelNewsOutsideAChannel(t *testing.T) {
	s := newSpec(t, specConfig())
	s.enter(me(0, 20, 0))
	s.feed(plOverview(4, botclient.ChannelPartyRow{LeaderName: "Beth", LeaderID: plBethID, Count: 2}),
		botclient.ExMPCCPartyInfoUpdate{LeaderID: plCoraID, LeaderName: "Cora", Count: 1, Added: true},
		botclient.ExMPCCShowPartyMemberInfo{Members: []botclient.ChannelMember{{ObjectID: plBethID}}})
	for _, f := range s.plPlay(2 * time.Minute) {
		if f.rule == "channel" {
			t.Fatalf("asked %x with no channel open, want nothing", f.raw)
		}
	}
}

// Features: party, arena.
//
// In an arena the bot keeps its channel's lists fresh: once the overview and a
// party's list are a minute old it asks for both again, by the rule channel,
// and not before (the news of a party's new leader or a joined member is not
// reported); the member lists outside an arena are asked for once.
func TestSpecPartyChannelRefreshesInAnArena(t *testing.T) {
	list := botwire.EncodeRequestExMPCCShowPartyMembersInfo(plBethID)
	s, _ := arenaSpecInside(t, arenaSpecConfig(t))
	s.feed(botclient.ExOpenMPCC{})
	s.plPlay(10 * time.Second)
	s.feed(plOverview(3, botclient.ChannelPartyRow{LeaderName: "Beth", LeaderID: plBethID, Count: 1}))
	s.plPlay(5 * time.Second)
	s.feed(botclient.ExMPCCShowPartyMemberInfo{Members: []botclient.ChannelMember{{ObjectID: plBethID}}})
	early := s.plPlay(50 * time.Second)
	if n := early.count(plOverviewAsk) + early.countRaw(list); n != 0 {
		t.Fatalf("%d asks within 50 s of the lists, want none", n)
	}
	late := s.plPlay(20 * time.Second)
	if late.count(plOverviewAsk) != 1 || late.countRaw(list) != 1 {
		t.Fatalf("%d overview asks and %d asks for Beth's list in the next 20 s, want one each", late.count(plOverviewAsk), late.countRaw(list))
	}
	for _, f := range late {
		if f.rule != "channel" {
			t.Errorf("frame of rule %q, want only rule channel", f.rule)
		}
	}
}

// Features: party, pvp, arena.
//
// A bot in an arena takes the players of its command channel for friends: it
// fights a player of its tier there, and spares the one in its channel.
func TestSpecPartyChannelMateIsSparedInTheArena(t *testing.T) {
	for _, tc := range []struct {
		name  string
		mate  bool
		fight bool
	}{{"a player out of the channel", false, true}, {"a channel mate", true, false}} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := arenaSpecInside(t, arenaSpecConfig(t))
			s.feed(botclient.ExOpenMPCC{})
			if tc.mate {
				s.feed(plOverview(3, botclient.ChannelPartyRow{LeaderName: "Other", LeaderID: arenaSpecOther, Count: 1}))
			}
			s.feed(arenaSpecPlayer(arenaSpecOther, "Other", 0, 4300))
			if got := arenaSpecActsOn(s.played(20*time.Second), "arena fight", arenaSpecOther); got != tc.fight {
				t.Fatalf("fought = %v, want %v", got, tc.fight)
			}
		})
	}
}
