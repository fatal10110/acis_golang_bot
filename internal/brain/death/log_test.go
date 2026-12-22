package death

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

// TestDiedRecord holds the record of the bot's own death: its keys and values
// read before the world clears the attackers, the killer by the hardest hitter
// and, for a player's hit, its name; one record a death; and the entered-dead
// flag with the trail of a life not yet begun.
func TestDiedRecord(t *testing.T) {
	r := newRig(t)
	r.settle()
	r.d.Ruled("attacked", at(-2*time.Second))
	r.d.Observe(at(-10 * time.Second))
	r.w.Self.HP = 40
	r.d.Observe(at(-time.Second))
	r.monster(wolfID, wolfNPC, 30, at(-time.Second))
	r.monster(boarID, boarNPC, 90, at(-time.Second))
	r.w.Apply(botclient.CharInfo{ObjectID: foeID, Name: "Foe", Pos: botclient.Point{X: 20}}, t0)
	r.w.Apply(botclient.Attack{AttackerID: foeID, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 10}}}, at(-time.Second))
	r.die(t0)
	rec := r.one("bot: died")
	for k, want := range map[string]any{
		"entered_dead": false, "character": "Bot", "char_level": 20.0, "class": 13.0, "spot": "", "earning": false,
		"rule": "farm", "npc": float64(boarNPC), "player": "Foe", "last_rule": "attacked", "last_rule_ago": "2s",
		"hp_trail": "100@-10s,40@-1s", "last_attacker_npc": 0.0, "z_drop": 0.0,
	} {
		if rec[k] != want {
			t.Errorf("record %q = %v, want %v", k, rec[k], want)
		}
	}
	r.die(at(time.Second))
	if got := r.records("bot: died"); len(got) != 1 {
		t.Errorf("%d records after a second Die for a dead bot, want one", len(got))
	}
}

// TestDiedRecordEntered holds a bot that entered the world dead to a record
// flagged entered_dead with an empty trail.
func TestDiedRecordEntered(t *testing.T) {
	r := newRig(t)
	r.die(t0)
	rec := r.one("bot: died")
	if rec["entered_dead"] != true || rec["hp_trail"] != "" || rec["npc"] != 0.0 {
		t.Errorf("record %v, want entered_dead with no trail and no killer", rec)
	}
}

// TestDeathNPCFallsBack holds the killer's template: the hardest hitting
// attacker, else the target it was engaged with, else its NPC target.
func TestDeathNPCFallsBack(t *testing.T) {
	r := newRig(t)
	if got := r.d.deathNPC(t0); got != 0 {
		t.Errorf("no attacker, no target: %d, want 0", got)
	}
	r.w.Apply(botclient.NPCInfo{ObjectID: boarID, NPCID: boarNPC, Attackable: true}, t0)
	r.w.Target = boarID
	if got := r.d.deathNPC(t0); got != boarNPC {
		t.Errorf("target: %d, want %d", got, boarNPC)
	}
	r.w.Target = leaderID
	r.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead"}, t0)
	if got := r.d.deathNPC(t0); got != 0 {
		t.Errorf("a player target: %d, want 0", got)
	}
}

// TestPenaltyLog holds the record of a death penalty the server raised: the
// level after an event above the mark before it, once the level was known.
func TestPenaltyLog(t *testing.T) {
	r := newRig(t)
	r.w.Apply(botclient.EtcStatusUpdate{}, t0)
	r.w.Apply(botclient.SystemMessage{ID: 1916, Number: 1}, t0)
	mark := facts.PenaltyMark{Level: 0, Known: false}
	r.d.PenaltyLog(mark)
	if got := r.records("bot: death penalty raised"); len(got) != 0 {
		t.Fatalf("a level never told logged %v", got)
	}
	mark = r.d.PenaltyMark()
	if !mark.Known || mark.Level != 1 {
		t.Fatalf("mark = %+v, want level 1 known", mark)
	}
	r.d.PenaltyLog(mark)
	if got := r.records("bot: death penalty raised"); len(got) != 0 {
		t.Fatalf("a level unchanged logged %v", got)
	}
	r.w.Apply(botclient.SystemMessage{ID: 1916, Number: 2}, at(time.Second))
	r.d.PenaltyLog(mark)
	rec := r.one("bot: death penalty raised")
	if rec["from"] != 1.0 || rec["death_penalty"] != 2.0 {
		t.Errorf("record %v, want 1 to 2", rec)
	}
}
