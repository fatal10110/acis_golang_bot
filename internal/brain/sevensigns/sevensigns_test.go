package sevensigns

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// The pages the errand reads, as short as the text that tells them apart (the
// recorded pages are the spec suite's).
var (
	greeting = `<html><body>Dusk Priestess:<br>The competition period has begun.<br>` + link(signsJoin) + `</body></html>`
	askPage  = `<html><body>Dusk Priestess:<br>Will you join?<br>` + link(signsAsk) + link(signsBack) + `</body></html>`
	sealsPg  = `<html><body>Dusk Priestess:<br>[ Choose a seal ]<br>` + link(signsPick(botclient.SealAvarice)) +
		link(signsPick(botclient.SealGnosis)) + link(signsStatus) + `</body></html>`
	statusPg = `<html><body>[Seal of Avarice: Revolutionaries of Dusk]<br>[Seal of Gnosis: Lords of Dawn]<br>` +
		`[Seal of Strife: Revolutionaries of Dusk]<br>` + link(signsBack) + `</body></html>`
	acceptedPg = `<html><body>Your application has been accepted.</body></html>`
	memberPg   = `<html><body>You're already a member of Revolutionaries of Dusk!<br>` + link(signsBack) + `</body></html>`
	deniedPg   = `<html><body>Participation Denied<br>` + link(signsBack) + `</body></html>`
	// validation2a is dusk_priest_2a: the validation Dusk won, with the hunting
	// grounds the owner of the Seal of Gnosis is teleported to.
	validation2a = `<html><body>The seal validation period is underway. The Revolutionaries of Dusk have vanquished the Lords of Dawn.<br>` +
		link(priestShop) + link(priestExchange) + link(signsHunting) + `</body></html>`
	// validation2c is the same without the hunting grounds.
	validation2c = `<html><body>The seal validation period is underway. The Revolutionaries of Dusk have vanquished the Lords of Dawn.<br>` +
		link(priestShop) + link(priestExchange) + `</body></html>`
)

// TestClassify holds the page texts that tell the priestess's pages apart.
func TestClassify(t *testing.T) {
	tests := []struct {
		name string
		html string
		want page
	}{
		{"greeting", greeting, links},
		{"member", memberPg, member},
		{"accepted", acceptedPg, accepted},
		{"denied", deniedPg, denied},
		{"status", statusPg, sealStatus},
		{"validation 2a", validation2a, validated},
		{"a validation page lacking Dusk's victory", `<html>The seal validation period is underway.</html>`, links},
	}
	for _, tt := range tests {
		if got := classify(tt.html); got != tt.want {
			t.Errorf("%s: classify = %d, want %d", tt.name, got, tt.want)
		}
	}
}

// TestDuskSeals holds the seals the status page names Dusk the owner of: Strife
// never.
func TestDuskSeals(t *testing.T) {
	gnosis := `[Seal of Avarice: Lords of Dawn] [Seal of Gnosis: Revolutionaries of Dusk] [Seal of Strife: Revolutionaries of Dusk]`
	tests := []struct {
		name string
		html string
		want []Seal
	}{
		{"Avarice and Strife", statusPg, []Seal{botclient.SealAvarice}},
		{"Gnosis and Strife", gnosis, []Seal{botclient.SealGnosis}},
		{"none", `[Seal of Avarice: Nothingness]`, nil},
	}
	for _, tt := range tests {
		if got := duskSeals(tt.html); !slices.Equal(got, tt.want) {
			t.Errorf("%s: duskSeals = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestVote holds the seal the sign-up votes: the preferred one when Dusk holds it
// or holds none, else a seal Dusk holds.
func TestVote(t *testing.T) {
	tests := []struct {
		name string
		held []Seal
		pref Seal
		want Seal
	}{
		{"none held", nil, botclient.SealGnosis, botclient.SealGnosis},
		{"the preferred one held", []Seal{botclient.SealAvarice, botclient.SealGnosis}, botclient.SealGnosis, botclient.SealGnosis},
		{"another held", []Seal{botclient.SealAvarice}, botclient.SealGnosis, botclient.SealAvarice},
	}
	for _, tt := range tests {
		if got := (&SevenSigns{held: tt.held}).vote(tt.pref); got != tt.want {
			t.Errorf("%s: vote = %d, want %d", tt.name, got, tt.want)
		}
	}
}

// TestEntersFarms holds the dungeons a membership opens (the trip's and the spots'
// reads): the competition's ssq_event for either seal; a validation Dusk won the
// necropolises, and the catacombs only when Dusk owns the Seal of Gnosis; nothing
// once what the priests told is over twelve hours old, for a bot that is no member
// or one whose gatekeeper of the seal turned it away.
func TestEntersFarms(t *testing.T) {
	const av, gn = botclient.SealAvarice, botclient.SealGnosis
	tests := []struct {
		name         string
		state        func(s *SevenSigns)
		at           time.Duration
		enterAv, gn  bool
		ev1, ev2, ev string // ssq_seal1_twilight, ssq_seal2_twilight and ssq_event farmed ("y") or not
	}{
		{"no read yet", func(*SevenSigns) {}, 0, false, false, "", "", ""},
		{"competition, a member", func(s *SevenSigns) { s.member, s.period, s.readAt = true, competition, t0 }, time.Hour, true, true, "", "", "y"},
		{"competition, no member", func(s *SevenSigns) { s.period, s.readAt = competition, t0 }, time.Hour, false, false, "", "", ""},
		{"competition, stale", func(s *SevenSigns) { s.member, s.period, s.readAt = true, competition, t0 }, signsFresh, false, false, "", "", ""},
		{"competition, Avarice refused", func(s *SevenSigns) {
			s.member, s.period, s.readAt = true, competition, t0
			s.Refused(av, t0)
		}, time.Hour, false, true, "", "", "y"},
		{"competition, both refused", func(s *SevenSigns) {
			s.member, s.period, s.readAt = true, competition, t0
			s.Refused(av, t0)
			s.Refused(gn, t0)
		}, time.Hour, false, false, "", "", ""},
		{"validation, Dusk owns Gnosis", func(s *SevenSigns) { s.member, s.period, s.readAt, s.gnosis = true, validation, t0, true }, time.Hour, true, true, "y", "y", ""},
		{"validation, no Gnosis", func(s *SevenSigns) { s.member, s.period, s.readAt = true, validation, t0 }, time.Hour, true, false, "y", "", ""},
		{"other period", func(s *SevenSigns) { s.member, s.period, s.readAt = true, other, t0 }, time.Hour, false, false, "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			tt.state(r.s)
			now := t0.Add(tt.at)
			if got := r.s.Enters(av, now); got != tt.enterAv {
				t.Errorf("Enters(Avarice) = %v, want %v", got, tt.enterAv)
			}
			if got := r.s.Enters(gn, now); got != tt.gn {
				t.Errorf("Enters(Gnosis) = %v, want %v", got, tt.gn)
			}
			for ev, want := range map[string]string{"ssq_seal1_twilight": tt.ev1, "ssq_seal2_twilight": tt.ev2, "ssq_event": tt.ev, "ssq_seal2_dawn": ""} {
				if got := r.s.Farms(ev, now); got != (want == "y") {
					t.Errorf("Farms(%s) = %v, want %v", ev, got, want == "y")
				}
			}
		})
	}
	// A bot of no member mode enters and farms nothing whatever it read.
	r := newRig(t)
	r.s.member, r.s.period, r.s.readAt = true, competition, t0
	r.persona.SevenSigns.Members = nil
	if r.s.Enters(av, t0) || r.s.Farms("ssq_event", t0) {
		t.Error("a bot that is no member enters or farms")
	}
	// The refusal holds for twelve hours, then the seal is asked again.
	r = newRig(t)
	r.s.member, r.s.period, r.s.readAt = true, competition, t0.Add(13*time.Hour)
	r.s.Refused(av, t0)
	if !r.s.Enters(av, t0.Add(13*time.Hour)) {
		t.Error("a refusal held past signsFresh")
	}
}

// TestSignUp walks the sign-up: one link a page, each the bypass of the priestess,
// to an accepted application, which makes the bot a member and ends the visit for
// twelve hours.
func TestSignUp(t *testing.T) {
	r := newRig(t)
	r.open()
	now := t0
	for _, step := range []struct{ html, cmd string }{
		{greeting, signsJoin},
		{askPage, signsAsk},
		{sealsPg, signsStatus},
		{statusPg, signsBack},
		{greeting, signsJoin},
		{askPage, signsAsk},
		{sealsPg, signsPick(botclient.SealAvarice)},
	} {
		r.page(step.html, now)
		a, ok := r.rule(now)
		if !ok || a.Kind() != botclient.ActBypass || string(a.Payload()) != string(bypassOf(step.cmd).Payload()) || a.Object() != priestObj {
			t.Fatalf("on %q: rule = %v %v, want the link %q", step.html[:40], a.Kind(), ok, step.cmd)
		}
		now = now.Add(time.Second)
	}
	r.page(acceptedPg, now)
	if a, ok := r.rule(now); ok {
		t.Fatalf("after the accepted page: rule = %v, want the visit over", a.Kind())
	}
	if r.s.Active() || !r.s.Enters(botclient.SealAvarice, now) || !r.s.Farms("ssq_event", now) {
		t.Fatal("the accepted application made no member whose visit is over")
	}
	// The next visit starts after the rest of twelve hours, not before.
	if r.s.start(now.Add(signsFresh - time.Minute)) {
		t.Error("a visit within the member's rest")
	}
	if !r.s.start(now.Add(signsFresh)) {
		t.Error("no visit after the member's rest")
	}
}

// TestVisitEnds holds how the priestess's answers end the visit: the rest it takes
// and the give-up it records.
func TestVisitEnds(t *testing.T) {
	tests := []struct {
		name   string
		html   string
		rest   time.Duration
		gaveUp map[string]uint64
	}{
		{"already a member", memberPg, signsFresh, map[string]uint64{}},
		{"denied", deniedPg, signsCycle, map[string]uint64{"signs/page/refused": 1}},
		{"a status page with no way back", `<html>[Seal of Avarice: Nothingness]</html>`, errand.ShunFor, map[string]uint64{"signs/page/no_link": 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.open()
			r.page(tt.html, t0)
			if _, ok := r.rule(t0); ok || r.s.Active() {
				t.Fatal("the visit goes on after the answer")
			}
			if got := r.giveUps(t0); !maps.Equal(got, tt.gaveUp) {
				t.Errorf("give-ups = %v, want %v", got, tt.gaveUp)
			}
			if r.s.restUntil != t0.Add(tt.rest) {
				t.Errorf("rest until %v, want %v", r.s.restUntil, t0.Add(tt.rest))
			}
		})
	}
}

// TestUnansweredLink holds a link the priestess never answers: given up as
// unanswered once its wait is over, the priestess left alone for ten minutes.
func TestUnansweredLink(t *testing.T) {
	r := newRig(t)
	r.open()
	r.page(greeting, t0)
	if a, ok := r.rule(t0); !ok || a.Kind() != botclient.ActBypass {
		t.Fatalf("rule = %v %v, want the link", a.Kind(), ok)
	}
	if a, ok := r.rule(t0.Add(time.Second)); !ok || a.Kind() != botclient.ActHold {
		t.Fatalf("while the answer is awaited: rule = %v %v, want a hold", a.Kind(), ok)
	}
	late := t0.Add(errand.ReplyWait)
	if _, ok := r.rule(late); ok || r.s.Active() {
		t.Fatal("the visit goes on after a link that was never answered")
	}
	if got, want := r.giveUps(late), map[string]uint64{"signs/link/unanswered": 1}; !maps.Equal(got, want) {
		t.Errorf("give-ups = %v, want %v", got, want)
	}
	if r.s.start(late.Add(errand.ShunFor - time.Second)) {
		t.Error("the shunned priestess is visited again within ten minutes")
	}
	if !r.s.start(late.Add(errand.ShunFor)) {
		t.Error("the priestess is left alone past ten minutes")
	}
}

// TestHeldLinksDoNotCount holds the cap of the visit's links: only a link that went
// out counts (Sent), so one the pacer holds and the rule offers again does not, and
// the eleventh link is given up as the cap, the priestess shunned.
func TestHeldLinksDoNotCount(t *testing.T) {
	r := newRig(t)
	r.open()
	r.page(greeting, t0)
	for range 5 {
		if a, ok := r.s.Rule(t0); !ok || a.Kind() != botclient.ActBypass {
			t.Fatalf("held link: rule = %v %v", a.Kind(), ok)
		}
	}
	if r.s.bypasses != 0 {
		t.Fatalf("%d links counted before any went out", r.s.bypasses)
	}
	now := t0
	for i := range signsBypasses {
		r.page(greeting, now)
		if a, ok := r.rule(now); !ok || a.Kind() != botclient.ActBypass {
			t.Fatalf("link %d: rule = %v %v", i+1, a.Kind(), ok)
		}
		now = now.Add(time.Second)
	}
	r.page(greeting, now)
	if _, ok := r.rule(now); ok || r.s.Active() {
		t.Fatal("an eleventh link went out")
	}
	if got, want := r.giveUps(now), map[string]uint64{"signs/page/bypass_cap": 1}; !maps.Equal(got, want) {
		t.Errorf("give-ups = %v, want %v", got, want)
	}
}

// TestStartGates holds who the visit starts for: a listed member with a first
// profession and a priestess in reach, not in combat, a shunned priestess left out.
func TestStartGates(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
		want  bool
	}{
		{"a member in sight", func(*rig) {}, true},
		{"not listed", func(r *rig) { r.persona.SevenSigns.Members = []string{"other"} }, false},
		{"the name's case", func(r *rig) { r.persona.SevenSigns.Members = []string{"BOT7"} }, true},
		{"no first profession", func(r *rig) { r.world.Self.ClassID = 0 }, false},
		{"resting", func(r *rig) { r.s.restUntil = t0.Add(time.Minute) }, false},
		{"shunned priestess", func(r *rig) { r.s.shunned.Set(priestNPC, t0.Add(time.Minute)) }, false},
		{"in combat", func(r *rig) { r.world.Self.InCombat = true }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			tt.setup(r)
			if _, got := r.s.Rule(t0); got != tt.want {
				t.Fatalf("a frame = %v, want %v", got, tt.want)
			}
		})
	}
}
