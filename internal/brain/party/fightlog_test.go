package party

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// fightRig is a lead bot of a healer in sight (Mate, class 30), a buffer last
// reported 5 s before the death (Abel, class 52) and a dead member never reported
// (Beth, class 2). The death is read at at(time.Minute).
func fightRig(t *testing.T) *srig {
	t.Helper()
	r := memberRig(t, tripFee, true)
	delete(r.w.Objects, leadID)
	r.p.SetSlot(leadSlot("Mate Abel Beth"))
	healer, buffer, dead := row(mateID, "Mate", 70), row(abelID, "Abel", 70), row(bethID, "Beth", 70)
	healer.ClassID, healer.HP, healer.MP, healer.MaxMP = 30, 45, 60, 100
	buffer.ClassID, buffer.MP, buffer.MaxMP = 52, 1, 4
	dead.ClassID, dead.HP = 2, 0
	r.window(selfID, healer, buffer, dead)
	r.w.Apply(botclient.CharInfo{ObjectID: mateID, Name: "Mate", Pos: Point{X: 300, Y: 400}}, t0)
	r.report(abelID, Point{X: 2000}, at(55*time.Second))
	return r
}

// mob puts monster n in sight and returns its object id.
func mob(r *srig, n int32) int32 {
	id := 0x20000000 + n
	r.w.Apply(botclient.NPCInfo{ObjectID: id, NPCID: 20001, Attackable: true, Pos: Point{X: 100}}, t0)
	return id
}

// TestMemberDeathFight holds what the death record of a bot of a bot party says of
// the fight (#1738): the monsters on the bot and on the party, whom each hit and
// since when, each mate's state, distance and last cast, and the bot's own cast.
func TestMemberDeathFight(t *testing.T) {
	sec := func(s int) time.Time { return at(time.Duration(s) * time.Second) }
	for _, tt := range []struct {
		name string
		run  func(r *srig)
		want map[string]any
	}{
		{name: "nothing seen", run: func(*srig) {}, want: map[string]any{
			"attackers": 0, "party_foes": "", "self_cast": "",
			"mates": "52 hp=100 mp=25 dist=2000 age=5s cast=|2 hp=0 mp=-1 dist=-1 age= cast=|30 hp=45 mp=60 dist=500 age=0s cast=",
		}},
		{name: "monsters on the party, the longest first", run: func(r *srig) {
			healers, mine := mob(r, 1), mob(r, 2)
			r.p.FoughtHit(healers, mateID, 0, sec(48))
			r.p.FoughtHit(mine, selfID, 0, sec(57))
			r.w.HitBy(mine, 10, sec(57))
			r.p.FoughtHit(healers, mateID, 4001, sec(56))
		}, want: map[string]any{"attackers": 1, "party_foes": "30@-12s,self@-3s"}},
		{name: "a monster silent past the window, one dead, a player's hit", run: func(r *srig) {
			gone, dead := mob(r, 1), mob(r, 2)
			r.p.FoughtHit(gone, selfID, 0, sec(30))
			r.w.HitBy(gone, 10, sec(30))
			r.p.FoughtHit(dead, selfID, 0, sec(55))
			r.w.HitBy(dead, 10, sec(55))
			r.w.Apply(botclient.Die{ObjectID: dead}, sec(56))
			r.w.Apply(botclient.CharInfo{ObjectID: talbotID, Name: "Talbot"}, t0)
			r.p.FoughtHit(talbotID, mateID, 0, sec(59))
		}, want: map[string]any{"attackers": 0, "party_foes": ""}},
		{name: "a player's hit is no attacker", run: func(r *srig) {
			r.w.Apply(botclient.CharInfo{ObjectID: talbotID, Name: "Talbot"}, t0)
			r.w.HitBy(talbotID, 10, sec(59))
		}, want: map[string]any{"attackers": 0}},
		{name: "a monster silent past the window is no attacker", run: func(r *srig) {
			r.w.HitBy(mob(r, 1), 10, sec(30))
		}, want: map[string]any{"attackers": 0}},
		{name: "a hit and a cast before the bot is in a party", run: func(r *srig) {
			r.w.Apply(botclient.PartySmallWindowDeleteAll{}, t0)
			r.p.FoughtHit(mob(r, 1), selfID, 0, sec(59))
			r.p.FoughtHit(selfID, selfID, 1015, sec(59))
			r.window(selfID, row(mateID, "Mate", 70))
		}, want: map[string]any{"party_foes": "", "self_cast": ""}},
		{name: "a death outside the bot party ends the log", run: func(r *srig) {
			r.p.FoughtHit(mateID, selfID, 1015, sec(10))
			r.p.SetSlot(Command{})
			r.p.MemberDeath(sec(20))
			r.p.SetSlot(leadSlot("Mate Abel Beth"))
		}, want: map[string]any{
			"mates": "52 hp=100 mp=25 dist=2000 age=5s cast=|2 hp=0 mp=-1 dist=-1 age= cast=|30 hp=45 mp=60 dist=500 age=0s cast=",
		}},
		{name: "a monster back after the window starts anew", run: func(r *srig) {
			id := mob(r, 1)
			r.p.FoughtHit(id, selfID, 0, sec(30))
			r.p.FoughtHit(id, mateID, 0, sec(56))
		}, want: map[string]any{"party_foes": "30@-4s"}},
		{name: "the last cast of each, on the bot, itself, a monster and a mate", run: func(r *srig) {
			id := mob(r, 1)
			r.p.FoughtHit(mateID, abelID, 1011, sec(50))
			r.p.FoughtHit(mateID, selfID, 1015, sec(58))
			r.p.FoughtHit(mateID, selfID, 0, sec(59))
			r.p.FoughtHit(abelID, abelID, 1229, sec(40))
			r.p.FoughtHit(selfID, id, 3, sec(59))
		}, want: map[string]any{
			"self_cast": "3>foe@-1s", "party_foes": "",
			"mates": "52 hp=100 mp=25 dist=2000 age=5s cast=1229>own@-20s|2 hp=0 mp=-1 dist=-1 age= cast=|30 hp=45 mp=60 dist=500 age=0s cast=1015>self@-2s",
		}},
		{name: "a life read once", run: func(r *srig) {
			r.p.FoughtHit(mob(r, 1), selfID, 0, sec(59))
			r.p.FoughtHit(mateID, selfID, 1015, sec(59))
			r.p.MemberDeath(sec(59))
		}, want: map[string]any{
			"party_foes": "",
			"mates":      "52 hp=100 mp=25 dist=2000 age=5s cast=|2 hp=0 mp=-1 dist=-1 age= cast=|30 hp=45 mp=60 dist=500 age=0s cast=",
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := fightRig(t)
			tt.run(r)
			got := memberDeathAttrs(t, r, at(time.Minute))
			for k, want := range tt.want {
				if got[k] != want {
					t.Errorf("%s = %v, want %v (all: %v)", k, got[k], want, got)
				}
			}
			if _, walk := got["join_leader"]; walk {
				t.Errorf("a leader's record says a walk to a leader: %v", got)
			}
		})
	}
}

// TestMemberDeathFightBounds holds that the record follows at most foesMax
// monsters, the one silent the longest making room.
func TestMemberDeathFightBounds(t *testing.T) {
	r := fightRig(t)
	for n := range int32(foesMax + 1) {
		r.p.FoughtHit(mob(r, n+1), selfID, 0, at(55*time.Second+time.Duration(n)*100*time.Millisecond))
	}
	// A player's hit is no monster's: it takes no monster's place.
	r.w.Apply(botclient.CharInfo{ObjectID: talbotID, Name: "Talbot"}, t0)
	r.p.FoughtHit(talbotID, selfID, 0, at(59*time.Second))
	got, _ := memberDeathAttrs(t, r, at(time.Minute))["party_foes"].(string)
	if foes := strings.Split(got, ","); len(foes) != foesMax || foes[0] != "self@-5s" {
		t.Errorf("party_foes = %q, want %d of them, the first hit at 55 s dropped", got, foesMax)
	}
}

// TestMemberDeathFightCasts holds that the record keeps at most castsMax casters,
// the one that cast the longest ago making room: a mate replaced in a full party.
func TestMemberDeathFightCasts(t *testing.T) {
	r := fightRig(t)
	mates := make([]botclient.PartyMember, castsMax-1)
	for n := range mates {
		id := int32(0x10000100 + n)
		mates[n] = row(id, "Caster"+strconv.Itoa(n), 70)
		mates[n].ClassID = int32(10 + n)
	}
	r.window(selfID, mates...)
	cast := func(id int32, sec int) { r.p.FoughtHit(id, id, 1229, at(time.Duration(sec)*time.Second)) }
	for n, m := range mates {
		cast(m.ObjectID, 10+n)
	}
	cast(selfID, 30)
	cast(mates[0].ObjectID, 31) // no longer the stalest, though the first one kept

	last := &mates[len(mates)-1]
	*last = row(0x10000200, "Newcomer", 70)
	last.ClassID = 99
	r.window(selfID, mates...)
	cast(last.ObjectID, 40)

	got := memberDeathAttrs(t, r, at(time.Minute))
	list, _ := got["mates"].(string)
	casts := map[string]string{}
	for _, m := range strings.Split(list, "|") {
		class, _, _ := strings.Cut(m, " ")
		_, casts[class], _ = strings.Cut(m, "cast=")
	}
	for class, want := range map[string]string{"10": "1229>own@-29s", "11": "", "12": "1229>own@-48s", "99": "1229>own@-20s"} {
		if casts[class] != want {
			t.Errorf("class %s cast = %q, want %q (mates %q)", class, casts[class], want, list)
		}
	}
	if got["self_cast"] != "1229>self@-30s" {
		t.Errorf("self_cast = %v, want the bot's own kept", got["self_cast"])
	}
}

// TestMemberDeathFightWho holds who writes the fight: a seated join member beside
// its walk, no bot outside a bot party.
func TestMemberDeathFightWho(t *testing.T) {
	r := memberRig(t, tripFee, true)
	r.p.FoughtHit(mob(r, 1), selfID, 0, at(59*time.Second))
	got := memberDeathAttrs(t, r, at(time.Minute))
	if got["join_leader"] != "Leader" || got["party_foes"] != "self@-1s" || got["mates"] == "" {
		t.Errorf("join member's record %v, want its walk and its fight", got)
	}

	r = memberRig(t, tripFee, true)
	r.p.SetSlot(Command{})
	r.p.FoughtHit(mob(r, 1), selfID, 0, at(59*time.Second))
	if got := r.p.MemberDeath(at(time.Minute)); got != nil {
		t.Errorf("a member of a player's party records %v, want nothing", got)
	}
}
