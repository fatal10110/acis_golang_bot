package botclient_test

import (
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// bookOf puts owner's roster entry holding book on the board.
func bookOf(reg *botclient.StoreRegistry, owner int32, book ...int32) {
	var e botclient.RosterEntry
	e.SetBook(book)
	reg.SetRoster(owner, &e)
}

// TestHoldForget (#1614): the registry names the recipe the most other workshops hold, with at least
// keepers of them, and counts no workshop that holds the deletion of the same recipe.
func TestHoldForget(t *testing.T) {
	now := time.Unix(1000, 0)
	for _, tt := range []struct {
		name      string
		books     map[int32][]int32
		deletable []int32
		want      int32
		knowers   int
	}{
		{name: "nobody else", books: map[int32][]int32{1: {10}}, deletable: []int32{10}},
		{name: "one other: it would be the last copy's company", books: map[int32][]int32{1: {10}, 2: {10}}, deletable: []int32{10}},
		{name: "two others", books: map[int32][]int32{1: {10}, 2: {10}, 3: {10}}, deletable: []int32{10}, want: 10, knowers: 2},
		{name: "the most known", books: map[int32][]int32{2: {10, 11}, 3: {10, 11}, 4: {11}}, deletable: []int32{10, 11}, want: 11, knowers: 3},
		{name: "a tie: the lowest id", books: map[int32][]int32{2: {10, 11}, 3: {10, 11}}, deletable: []int32{11, 10}, want: 10, knowers: 2},
		{name: "not one of the deletable", books: map[int32][]int32{2: {10}, 3: {10}}, deletable: []int32{11}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reg := botclient.NewStoreRegistry(nil, nil, 5, 150)
			for o, b := range tt.books {
				bookOf(reg, o, b...)
			}
			got, knowers := reg.HoldForget(1, tt.deletable, 2, now)
			if got != tt.want || knowers != tt.knowers {
				t.Fatalf("HoldForget = %d (%d knowers), want %d (%d)", got, knowers, tt.want, tt.knowers)
			}
		})
	}
}

// TestHoldForgetOneOwner (#1614): two workshops never delete a recipe on the same count. With two
// others beside the first, a second finds one only and keeps its recipe; with three it goes too.
// A hold ends with its release, when the holder's entry lacks the recipe, and after HeldTTL.
func TestHoldForgetOneOwner(t *testing.T) {
	now := time.Unix(1000, 0)
	reg := botclient.NewStoreRegistry(nil, nil, 5, 150)
	for o := int32(1); o <= 3; o++ {
		bookOf(reg, o, 10)
	}
	hold := func(owner int32, at time.Time) int32 {
		id, _ := reg.HoldForget(owner, []int32{10}, 2, at)
		return id
	}
	if hold(1, now) != 10 || hold(2, now) != 0 {
		t.Fatal("three holders: the first deletes, the second must not")
	}
	if hold(1, now) != 10 {
		t.Fatal("the holder asks again: the same recipe")
	}
	reg.ReleaseForget(1)
	if hold(2, now) != 10 {
		t.Fatal("after the release the second deletes")
	}
	if hold(1, now.Add(botclient.HeldTTL-time.Second)) != 0 {
		t.Fatal("the second's hold stands until HeldTTL")
	}
	if hold(1, now.Add(botclient.HeldTTL)) != 10 {
		t.Fatal("past HeldTTL the hold is gone")
	}
	reg.ReleaseForget(1)
	bookOf(reg, 4, 10)
	if hold(1, now) != 10 || hold(2, now) != 10 || hold(3, now) != 0 {
		t.Fatal("four holders: two delete, the third must not")
	}
	// 1 and 2 published their books without the recipe: two hold it, so nobody else may.
	bookOf(reg, 1)
	bookOf(reg, 2)
	if hold(3, now) != 0 || hold(4, now) != 0 {
		t.Fatal("the last two copies stay")
	}
	// The entry lacking the recipe ended 1's hold: with the recipe back it counts again.
	bookOf(reg, 1, 10)
	if hold(3, now) != 10 {
		t.Fatal("1 holds the recipe again and counts")
	}
}

// TestHoldForgetConcurrent (#1614): workshops asking at once keep two copies.
func TestHoldForgetConcurrent(t *testing.T) {
	const holders = 8
	reg := botclient.NewStoreRegistry(nil, nil, 5, 150)
	for o := int32(1); o <= holders; o++ {
		bookOf(reg, o, 10)
	}
	granted := make(chan int32, holders)
	var wg sync.WaitGroup
	for o := int32(1); o <= holders; o++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if id, _ := reg.HoldForget(o, []int32{10}, 2, time.Unix(1000, 0)); id != 0 {
				granted <- o
			}
		}()
	}
	wg.Wait()
	if len(granted) != holders-2 {
		t.Fatalf("%d of %d may delete, want %d", len(granted), holders, holders-2)
	}
}

// TestHoldForgetSameAgain (#1614): a holder that asks again gets the recipe it holds, though another
// is by then known by more: its frame may be on the server already. Once two no longer hold it, it
// gets another.
func TestHoldForgetSameAgain(t *testing.T) {
	now := time.Unix(1000, 0)
	reg := botclient.NewStoreRegistry(nil, nil, 5, 150)
	bookOf(reg, 2, 10, 11)
	bookOf(reg, 3, 10, 11)
	deletable := []int32{10, 11}
	if id, _ := reg.HoldForget(1, deletable, 2, now); id != 10 {
		t.Fatalf("first = %d, want 10", id)
	}
	bookOf(reg, 4, 11)
	if id, n := reg.HoldForget(1, deletable, 2, now); id != 10 || n != 2 {
		t.Fatalf("again = %d (%d), want 10 (2)", id, n)
	}
	bookOf(reg, 3, 11)
	if id, n := reg.HoldForget(1, deletable, 2, now); id != 11 || n != 3 {
		t.Fatalf("10 held by one = %d (%d), want 11 (3)", id, n)
	}
}
