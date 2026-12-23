package sevensigns

import (
	"testing"
	"time"
)

// TestMembershipRead holds what a competition greeting (the sign-up link) tells of
// a membership the errand read before: a member of the last validation, one read a
// cycle ago and one never told a period are of a past competition and sign up
// again; the recruitment greeting (no link) drops the membership.
func TestMembershipRead(t *testing.T) {
	recruitment := `<html><body>Dusk Priestess:<br>The recruitment period has begun.</body></html>`
	tests := []struct {
		name       string
		member     bool
		period     period
		readAt     time.Time
		html       string
		wantCmd    string
		wantRest   time.Duration
		wantMember bool
		wantPeriod period
	}{
		{name: "competition, not a member: participate", html: greeting, wantCmd: signsJoin, wantPeriod: competition},
		{name: "competition, a member: done", member: true, period: competition, readAt: t0, html: greeting, wantRest: signsFresh, wantMember: true, wantPeriod: competition},
		{name: "a member of the last validation: participate again", member: true, period: validation, readAt: t0.Add(-time.Hour), html: greeting, wantCmd: signsJoin, wantPeriod: competition},
		{name: "a membership read a cycle ago: participate again", member: true, period: competition, readAt: t0.Add(-signsCycle), html: greeting, wantCmd: signsJoin, wantPeriod: competition},
		{name: "a member never told a period: participate", member: true, html: greeting, wantCmd: signsJoin, wantPeriod: competition},
		{name: "recruitment: the membership of a cycle past", member: true, period: competition, readAt: t0, html: recruitment, wantRest: signsFresh, wantPeriod: other},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.open()
			r.s.member, r.s.period, r.s.readAt = tt.member, tt.period, tt.readAt
			r.page(tt.html, t0)
			cmd, rest := r.s.next(t0)
			if cmd != tt.wantCmd || (cmd == "" && rest != tt.wantRest) {
				t.Fatalf("next = %q rest %v, want %q rest %v", cmd, rest, tt.wantCmd, tt.wantRest)
			}
			if r.s.member != tt.wantMember || r.s.period != tt.wantPeriod {
				t.Fatalf("member %v period %d, want %v %d", r.s.member, r.s.period, tt.wantMember, tt.wantPeriod)
			}
		})
	}
}
