package brain

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

func sendAction(k botclient.ActionKind) botclient.Action {
	var a botclient.Action
	a.SetKind(k)
	a.SetPayload([]byte{byte(k)})
	return a
}

func TestSendNames(t *testing.T) {
	seen := map[string]bool{}
	for _, n := range sentNames {
		if seen[n] {
			t.Errorf("hook %q listed twice", n)
		}
		seen[n] = true
	}
	// guardSent before fightSent (TestSpecOrderGuardBeforeFightCount): the
	// fight counter reads what the guard kept.
	if i, j := slices.Index(sentNames, "guardSent"), slices.Index(sentNames, "fightSent"); i != 0 || j != 1 {
		t.Errorf("guardSent at %d, fightSent at %d, want the first two", i, j)
	}
}

func TestSendSupplyIsChecked(t *testing.T) {
	run := func(botclient.Action, time.Time) {}
	tests := []struct {
		name string
		do   func(b *Brain)
		want string
	}{
		{"a hook not in the list", func(b *Brain) { b.supplySent("nothing", []botclient.ActionKind{botclient.ActMove}, run) }, `"nothing" is not in the list`},
		{"no kind", func(b *Brain) { b.supplySent("moveSent", nil, run) }, `declares no kind`},
		{"a kind twice", func(b *Brain) {
			b.supplySent("moveSent", []botclient.ActionKind{botclient.ActMove, botclient.ActMove}, run)
		}, `a kind twice`},
		{"no run", func(b *Brain) { b.supplySent("moveSent", []botclient.ActionKind{botclient.ActMove}, nil) }, `has no run`},
		{"a hook twice", func(b *Brain) {
			b.supplySent("moveSent", []botclient.ActionKind{botclient.ActMove}, run)
			b.supplySentEvery("moveSent", run)
		}, `supplied twice`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got any
			func() {
				defer func() { got = recover() }()
				ruleRig(t, nil, ruleEntry(botclient.FeatureCombat, tc.do))
			}()
			if msg, _ := got.(string); !strings.Contains(msg, tc.want) {
				t.Fatalf("panic = %v, want one containing %q", got, tc.want)
			}
		})
	}
}

// TestSendHooksRunForTheirDeclaredKinds holds the lists to the declarations:
// a hook runs for every kind it declared and for no other, and in the list's
// order whatever order it was supplied in.
func TestSendHooksRunForTheirDeclaredKinds(t *testing.T) {
	kinds := []botclient.ActionKind{
		botclient.ActAttack, botclient.ActCast, botclient.ActMove, botclient.ActSitStand,
		botclient.ActUseItem, botclient.ActTalk, botclient.ActChatReply,
	}
	type decl struct {
		name  string
		kinds []botclient.ActionKind // nil for every kind
	}
	// Supplied in the reverse of the list's order.
	decls := []decl{
		{"lootSent", []botclient.ActionKind{botclient.ActMove}},
		{"navSegmentSent", []botclient.ActionKind{botclient.ActMove, botclient.ActTalk}},
		{"cureSent", []botclient.ActionKind{botclient.ActUseItem}},
		{"raiseSent", []botclient.ActionKind{botclient.ActCast, botclient.ActUseItem}},
		{"castSent", []botclient.ActionKind{botclient.ActCast}},
		{"fightSent", nil},
		{"guardSent", nil},
	}
	for _, k := range kinds {
		var ran []string
		rig := ruleRig(t, nil, ruleEntry(botclient.FeatureCombat, func(b *Brain) {
			for _, d := range decls {
				run := func(a botclient.Action, now time.Time) {
					if a.Kind() != k || !now.Equal(t0) {
						t.Errorf("hook %s ran for %v at %v", d.name, a.Kind(), now)
					}
					ran = append(ran, d.name)
				}
				if d.kinds == nil {
					b.supplySentEvery(d.name, run)
				} else {
					b.supplySent(d.name, d.kinds, run)
				}
			}
		}))
		var want []string
		for _, n := range sentNames {
			for _, d := range decls {
				if d.name == n && (d.kinds == nil || slices.Contains(d.kinds, k)) {
					want = append(want, n)
				}
			}
		}
		for _, h := range rig.b.sentHooks {
			h(sendAction(k), t0)
		}
		if !slices.Equal(ran, want) {
			t.Errorf("kind %v: hooks ran %v, want %v", k, ran, want)
		}
	}
}

func TestSendNoHooksAddsNone(t *testing.T) {
	if r := newRig(t, nil); len(r.b.sentHooks) != 0 {
		t.Errorf("a brain with no hook has %d sent entries", len(r.b.sentHooks))
	}
}

// TestSendHooksFollowTheFrame holds the hooks to the kernel's send: they run
// after the pacer took the frame, the writer wrote it and the metrics counted
// it, and not at all for a frame the pacer held back or the writer failed.
func TestSendHooksFollowTheFrame(t *testing.T) {
	setup := func(t *testing.T) (*rig, *int) {
		var n int
		r := ruleRig(t, nil, ruleEntry(botclient.FeatureCombat, func(b *Brain) {
			b.supplySentEvery("guardSent", func(botclient.Action, time.Time) { n++ })
		}))
		r.b.start(t0)
		return r, &n
	}
	t.Run("the hook sees the frame written and the pacer stamped", func(t *testing.T) {
		r, n := setup(t)
		var written int
		var stamped time.Time
		r.b.sentHooks = append(r.b.sentHooks, func(botclient.Action, time.Time) {
			written, stamped = r.out.count(), r.b.pace.LastSent()
		})
		ok, err := r.b.send(sendAction(botclient.ActMove), at(time.Second))
		if err != nil || !ok || *n != 1 {
			t.Fatalf("ok=%v err=%v hook ran %d", ok, err, *n)
		}
		if written != 1 || !stamped.Equal(at(time.Second)) {
			t.Errorf("after the hook list started: %d frames written, pacer stamped %v", written, stamped)
		}
	})
	t.Run("a frame the pacer holds back runs no hook", func(t *testing.T) {
		r, n := setup(t)
		sent := 0
		for range 40 {
			if ok, err := r.b.send(sendAction(botclient.ActMove), at(0)); err != nil {
				t.Fatal(err)
			} else if ok {
				sent++
			}
		}
		if sent == 0 || sent >= 40 || *n != sent || r.out.count() != sent {
			t.Errorf("sent %d of 40, hooks ran %d, frames %d", sent, *n, r.out.count())
		}
	})
	t.Run("a failed write runs no hook", func(t *testing.T) {
		r, n := setup(t)
		r.out.err = errors.New("pipe broke")
		if ok, err := r.b.send(sendAction(botclient.ActMove), at(0)); ok || err == nil || *n != 0 {
			t.Errorf("ok=%v err=%v hook ran %d", ok, err, *n)
		}
	})
}
