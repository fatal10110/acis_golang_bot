package death

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestDiedRecordMemberWalk holds the walk a death record names: what party adds for
// a join member (#1732), nothing when party answers nil, and on every death the last
// rule of the life that says what the bot was on, the rules that answer a fight
// aside (#1690).
func TestDiedRecordMemberWalk(t *testing.T) {
	for _, tt := range []struct {
		name string
		walk []any
		want map[string]any
	}{
		{
			name: "a join member", walk: []any{"walk", "joining"},
			want: map[string]any{"walk": "joining", "walk_rule": "follow", "walk_rule_ago": "9s", "last_rule": "attacked"},
		},
		{name: "no member", want: map[string]any{"walk": nil, "walk_rule": "follow", "walk_rule_ago": "9s"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.settle()
			r.d.Hooks().MemberWalk = func(time.Time) []any { return tt.walk }
			r.d.Ruled("follow", at(-9*time.Second))
			r.d.Ruled("outnumbered", at(-3*time.Second))
			r.d.Ruled("attacked", at(-time.Second))
			r.die(t0)
			rec := r.one("bot: died")
			for k, want := range tt.want {
				if rec[k] != want {
					t.Errorf("%s = %v, want %v", k, rec[k], want)
				}
			}
		})
	}
}

// TestDiedRecordWalkRulePerLife holds that the walk rule of a life ended is not the
// next one's.
func TestDiedRecordWalkRulePerLife(t *testing.T) {
	r := newRig(t)
	r.settle()
	r.d.Hooks().MemberWalk = func(time.Time) []any { return []any{"walk", "joining"} }
	r.d.Ruled("follow", at(-9*time.Second))
	r.die(t0)
	r.d.Ruled("attacked", at(time.Second))
	r.w.Apply(botclient.Revive{ObjectID: selfID}, at(time.Second))
	r.d.Revived(botclient.Revive{ObjectID: selfID}, at(time.Second))
	r.die(at(2 * time.Second))
	recs := r.records("bot: died")
	if len(recs) != 2 || recs[1]["walk_rule"] != "" || recs[1]["walk_rule_ago"] != "" {
		t.Errorf("records %v, want a second one with no walk rule", recs)
	}
}
