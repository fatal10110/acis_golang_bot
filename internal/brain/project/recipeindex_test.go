package project

import (
	"reflect"
	"testing"
)

// TestProjectsShareRecipeTables holds that the projects of one process read one scroll table and
// one recipe id list, not a copy each (#1733).
func TestProjectsShareRecipeTables(t *testing.T) {
	r := newRig(t, nil, noProject)
	a, b := New(r.pj.d), New(r.pj.d)
	if reflect.ValueOf(a.recipeScrolls()).Pointer() != reflect.ValueOf(b.recipeScrolls()).Pointer() {
		t.Error("two projects have each their own scroll table")
	}
	if len(a.recipeScrolls()) == 0 {
		t.Fatal("the scroll table is empty")
	}
	if len(a.recipeBook()) == 0 || &a.recipeBook()[0] != &b.recipeBook()[0] {
		t.Error("two projects have each their own recipe id list")
	}
}
