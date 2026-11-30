package botclient

import (
	"slices"
	"testing"
	"time"
)

// TestAuthoritySetCommanders: a commander the panel adds while the bots run
// is obeyed at once, and one it removes is refused at once, its hooks too
// (#855).
func TestAuthoritySetCommanders(t *testing.T) {
	const added = int32(0x30000077)
	a := NewAuthority(AuthorityConfig{Commanders: []int32{gmID}, Clock: newFakeClock(t0)})
	follow := func(id int32, name string) tell { return tell{sender: id, name: name, cmd: command{kind: cmdFollow}} }
	if v, done := a.ask(follow(added, "Added"), t0, nil); !done || v.ok {
		t.Fatalf("before the change: %+v, %v; want refused at once", v, done)
	}
	a.SetCommanders([]int32{added, gmID})
	if got := a.Commanders(); !slices.Equal(got, []int32{gmID, added}) {
		t.Fatalf("commanders %v, want [%d %d]", got, gmID, added)
	}
	if v, done := a.ask(follow(added, "Added"), at(time.Second), nil); !done || !v.ok {
		t.Fatalf("added commander: %+v, %v; want obeyed at once", v, done)
	}
	// gmID whispered, so its hooks know it out of sight.
	if v, done := a.ask(follow(gmID, "Far"), at(time.Second), nil); !done || !v.ok {
		t.Fatalf("kept commander: %+v, %v; want obeyed", v, done)
	}
	p := a.Hooks(Persona{})
	w := newTestWorld(t)
	if !p.JoinParty(w, "Far", at(2*time.Second)) {
		t.Fatal("a commander who whispered is not known before the removal")
	}

	a.SetCommanders([]int32{added})
	if v, done := a.ask(follow(gmID, "Far"), at(3*time.Second), nil); !done || v.ok {
		t.Fatalf("removed commander: %+v, %v; want refused at once", v, done)
	}
	if a.knows(gmID, at(3*time.Second)) || p.JoinParty(w, "Far", at(3*time.Second)) {
		t.Fatal("a removed commander is still known to the hooks")
	}
	if v, done := a.ask(follow(added, "Added"), at(4*time.Second), nil); !done || !v.ok {
		t.Fatalf("kept commander after the removal: %+v, %v; want obeyed", v, done)
	}
}

// TestAuthorityCommandersWithDatabase: with a database the commanders are
// answered at once and every other sender is checked.
func TestAuthorityCommandersWithDatabase(t *testing.T) {
	db := newFakeLevels(map[int32]levelRow{pcID: {level: 7}})
	a := NewAuthority(AuthorityConfig{Lookup: db, Clock: newFakeClock(t0)})
	a.SetCommanders([]int32{gmID})
	if v, done := a.ask(tell{sender: gmID, name: "GM"}, t0, nil); !done || !v.ok {
		t.Fatalf("commander: %+v, %v; want obeyed at once", v, done)
	}
	reply := make(chan verdict, 1)
	if _, done := a.ask(tell{sender: pcID, name: "other"}, t0, reply); done {
		t.Fatal("a sender not a commander answered at once, want a database check")
	}
	if v := answer(t, a, reply); !v.ok {
		t.Fatalf("database GM refused: %+v", v)
	}
	if got := db.count(gmID); got != 0 {
		t.Fatalf("%d queries for the commander, want none", got)
	}
}

// TestAuthoritySetMinLevel: a new minimum level drops the cached verdicts,
// so a sender refused at the old level is checked again at once.
func TestAuthoritySetMinLevel(t *testing.T) {
	db := newFakeLevels(map[int32]levelRow{pcID: {level: 5}, gmID: {level: 8}})
	clock := newFakeClock(t0)
	a := NewAuthority(AuthorityConfig{Lookup: db, Clock: clock})
	a.SetCommanders([]int32{0x30000077})
	reply := make(chan verdict, 1)
	ask := func(id int32, now time.Time) (verdict, bool) {
		return a.ask(tell{sender: id, name: "x", cmd: command{kind: cmdStay}}, now, reply)
	}
	for _, id := range []int32{pcID, gmID} {
		if _, done := ask(id, t0); done {
			t.Fatalf("id %d answered at once", id)
		}
		answer(t, a, reply)
	}
	if v, done := ask(pcID, at(time.Second)); !done || v.ok {
		t.Fatalf("level 5 under the isGM levels: %+v, %v; want refused from the cache", v, done)
	}
	a.SetMinLevel(5)
	if _, done := ask(pcID, at(2*time.Second)); done {
		t.Fatal("a sender refused at the old level answered from the cache, want a new check")
	}
	if v := answer(t, a, reply); !v.ok {
		t.Fatalf("level 5 at min level 5 refused: %+v", v)
	}
	if !a.knows(pcID, at(3*time.Second)) {
		t.Fatal("level 5 not known after its check")
	}
	if a.knows(gmID, at(3*time.Second)) {
		t.Fatal("a GM confirmed at the old level is still known, want it checked again")
	}
	if !a.knows(0x30000077, at(3*time.Second)) {
		t.Fatal("a commander forgotten by the level change")
	}
	// The same level changes nothing.
	a.SetMinLevel(5)
	if !a.knows(pcID, at(4*time.Second)) {
		t.Fatal("setting the same level dropped the cache")
	}
}
