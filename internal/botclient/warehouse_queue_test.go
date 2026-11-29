package botclient

import (
	"maps"
	"testing"
	"time"
)

// TestPrivateQueueOrder checks the private request queue's fixed order
// (#783, docs/crafter-market.md section 1.1): of two sources queued the
// earlier is taken first, the other next, then none; ahead sees only
// earlier sources.
func TestPrivateQueueOrder(t *testing.T) {
	order := []privateSource{sourceLook, sourceStash, sourceValuables, sourceProject, sourceWorkshop}
	for i, hi := range order {
		for _, lo := range order[i+1:] {
			var q privateQueue
			q.put(lo, privateWithdraw)
			q.put(hi, privateLook)
			if !q.ahead(lo) || q.ahead(hi) {
				t.Errorf("%d, %d queued: ahead(%d) %v ahead(%d) %v, want only the later one behind", hi, lo, lo, q.ahead(lo), hi, q.ahead(hi))
			}
			for _, want := range []privateSource{hi, lo} {
				if _, s, ok := q.take(); !ok || s != want {
					t.Fatalf("%d, %d queued: took %d %v, want %d", hi, lo, s, ok, want)
				}
			}
			if _, _, ok := q.take(); ok || q.pending() {
				t.Fatalf("%d, %d queued: a third request taken", hi, lo)
			}
		}
	}
	var q privateQueue
	q.put(sourceStash, privateLook)
	q.put(sourceStash, WarehouseRequest{})
	if q.pending() {
		t.Fatal("an empty put left the source's request queued")
	}
}

// TestPrivateQueueStart checks that one queued request runs at a time,
// the earlier source's first, the other's once it ends; and that a source
// whose request does not run (startPrivate) leaves nothing queued, the
// earlier source's request running instead.
func TestPrivateQueueStart(t *testing.T) {
	t.Run("the earlier first, then the other", func(t *testing.T) {
		b := newPrivateBrain(t)
		b.wh.queue.put(sourceValuables, privateWithdraw)
		b.wh.queue.put(sourceLook, privateLook)
		if !b.startWarehouse(t0) || b.wh.from != sourceLook || !b.wh.req.Look || !b.wh.req.Private {
			t.Fatalf("first start: from %d req %+v, want the look", b.wh.from, b.wh.req)
		}
		if b.startWarehouse(t0) || b.wh.from != sourceLook {
			t.Fatalf("second start while the look runs: from %d, want the look kept", b.wh.from)
		}
		b.wh.end()
		if !b.startWarehouse(t0) || b.wh.from != sourceValuables || len(b.wh.req.Withdraw) != 1 || b.wh.queue.pending() {
			t.Fatalf("after the look: from %d req %+v queue %+v, want the withdrawal and nothing queued", b.wh.from, b.wh.req, b.wh.queue)
		}
	})
	t.Run("a later source's start runs the earlier one", func(t *testing.T) {
		b := newPrivateBrain(t)
		b.wh.queue.put(sourceLook, privateLook)
		if b.startPrivate(sourceValuables, privateWithdraw, t0) {
			t.Fatal("startPrivate(valuables) = true, want false behind the look")
		}
		if !b.wh.running || b.wh.from != sourceLook || b.wh.queue.pending() {
			t.Fatalf("running %v from %d queue %+v, want the look running and nothing queued", b.wh.running, b.wh.from, b.wh.queue)
		}
	})
	t.Run("not due: nothing queued", func(t *testing.T) {
		b := newPrivateBrain(t)
		b.wh.retryAt = t0.Add(time.Second)
		if b.startPrivate(sourceLook, privateLook, t0) || b.wh.running || b.wh.queue.pending() {
			t.Fatalf("running %v queue %+v, want no request", b.wh.running, b.wh.queue)
		}
	})
}

// TestPrivateQueueMarks checks the valuables deposit's ledger marks
// (markDeposited, #783): applied when its request starts, also one the
// start then ends (no keeper, the carried checks: tried, as before the
// queue); a request dropped from the queue before it starts (an open not
// due, the look ahead of it) leaves the marks it found.
func TestPrivateQueueMarks(t *testing.T) {
	sword := []WarehouseRow{{TemplateID: swordTemplate, Count: 1, Object: whCarriedSword.ObjectID}}
	prior, marked := map[int32]int32{99: 1}, map[int32]int32{whCarriedSword.ObjectID: 1}
	for _, tt := range []struct {
		name  string
		src   privateSource
		req   WarehouseRequest
		setup func(b *Brain)
		runs  bool
		want  map[int32]int32
	}{
		{name: "started: marked", src: sourceValuables, req: privateReq(WarehouseRequest{Deposit: sword}), runs: true, want: marked},
		{name: "started, no keeper in reach: marked", src: sourceValuables, req: privateReq(WarehouseRequest{Deposit: sword, Anchor: Point{X: 50000}}), want: marked},
		{
			name: "started, nothing carried to deposit: marked", src: sourceValuables,
			req: privateReq(WarehouseRequest{Deposit: []WarehouseRow{{TemplateID: animalSkin, Count: 1, Object: 555}}}), want: map[int32]int32{555: 1},
		},
		{
			name: "dropped, an open not due: rolled back", src: sourceValuables, req: privateReq(WarehouseRequest{Deposit: sword}),
			setup: func(b *Brain) { b.wh.retryAt = t0.Add(time.Second) }, want: prior,
		},
		{
			name: "dropped, the look ahead: rolled back", src: sourceValuables, req: privateReq(WarehouseRequest{Deposit: sword}),
			setup: func(b *Brain) { b.wh.queue.put(sourceLook, privateLook) }, want: prior,
		},
		{name: "the stash's deposit: not marked", src: sourceStash, req: privateReq(WarehouseRequest{Deposit: sword, stash: true}), runs: true, want: prior},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := newPrivateBrain(t, adenaStack(1000), whCarriedSword)
			b.wh.private.Known = true
			b.cfg.valuables.deposited = maps.Clone(prior)
			if tt.setup != nil {
				tt.setup(b)
			}
			if got := b.startPrivate(tt.src, tt.req, t0); got != tt.runs {
				t.Fatalf("startPrivate = %v, want %v (deposit %+v)", got, tt.runs, b.wh.private.Deposit)
			}
			if !maps.Equal(b.cfg.valuables.deposited, tt.want) {
				t.Fatalf("marks %v, want %v", b.cfg.valuables.deposited, tt.want)
			}
		})
	}
}

// TestStashQueueOrder checks queueStash against the private queue: a
// request queued ahead of the stash (the look's) keeps it waiting, stashDue
// still set; one queued behind it (a recipe project's) lets the stash start
// first and stays queued.
func TestStashQueueOrder(t *testing.T) {
	now := at(time.Hour)
	t.Run("look queued ahead", func(t *testing.T) {
		b := newStashBrain(t, adenaStack(1000), whCarriedSkins)
		b.wh.queue.put(sourceLook, privateLook)
		b.queueStash(now)
		if b.wh.running || !b.stashDue || b.wh.queue[sourceLook].empty() {
			t.Fatalf("running %v stashDue %v queue %+v, want no start, the stash still due, the look queued", b.wh.running, b.stashDue, b.wh.queue)
		}
	})
	t.Run("project queued behind", func(t *testing.T) {
		b := newStashBrain(t, adenaStack(1000), whCarriedSkins)
		b.wh.queue.put(sourceProject, privateWithdraw)
		b.queueStash(now)
		if !b.wh.running || b.wh.from != sourceStash || !b.wh.req.stash || b.stashDue {
			t.Fatalf("running %v from %d req %+v stashDue %v, want the stash running", b.wh.running, b.wh.from, b.wh.req, b.stashDue)
		}
		if b.wh.queue[sourceProject].empty() || b.wh.queue.ahead(sourceProject) {
			t.Fatalf("queue %+v, want only the project's request left queued", b.wh.queue)
		}
	})
}
