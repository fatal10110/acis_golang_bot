package botclient

import (
	"testing"
	"time"
)

// TestProjectSurface holds the book's wrappers to the fields they stand for: the open project, the
// play time, the abandoned recipes and the status the Bot publishes.
func TestProjectSurface(t *testing.T) {
	started := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	book := NewProjectBook(&Project{Recipe: 7, Product: 9, Started: started})
	if got := book.Open(); got.Recipe != 7 || got.Product != 9 || !got.Started.Equal(started) {
		t.Fatalf("Open = %+v, want the kept project", got)
	}
	book.AddPlayed(time.Minute)
	book.Drop(3)
	if st := book.Status(); st == nil || st.Played != time.Minute || !book.Dropped(3) || book.Dropped(7) {
		t.Fatalf("status %+v, dropped(3) %v, dropped(7) %v after a minute and Drop(3)", book.Status(), book.Dropped(3), book.Dropped(7))
	}
	book.SetOpen(Project{})
	if book.Status() != nil || book.Open().Recipe != 0 {
		t.Errorf("status %+v after SetOpen of none, want nil", book.Status())
	}
	if NewProjectBook(nil).Status() != nil || NewProjectBook(&Project{Product: 5}).Status() != nil {
		t.Error("a book kept from nil or from a project with no recipe holds one")
	}
	var none *ProjectBook
	if none.Open().Recipe != 0 || none.Dropped(1) || none.Status() != nil {
		t.Error("a nil book is not empty")
	}
}
