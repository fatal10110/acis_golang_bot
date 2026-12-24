package crafting

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilReceivers calls each exported method of Crafting on a nil receiver, with the zero
// value of every argument: none panics. The answers a caller reads are the off answers of
// docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var c *Crafting
	v := reflect.ValueOf(c)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Crafting panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if c.Plays() || c.Busy() || c.Hooks() != nil || c.Status(t0) != nil {
		t.Error("a nil Crafting is on")
	}
	if req, owns := c.Want(t0); owns || !empty(req) {
		t.Errorf("Want of a nil Crafting = %+v %v, want none and not owned", req, owns)
	}
	for name, row := range map[string]func(time.Time) (Action, bool){"announce": c.Announce, "recipe": c.Recipe, "craft": c.Craft} {
		if a, ok := row(t0); ok || a.Kind() != botclient.ActHold {
			t.Errorf("%s of a nil Crafting = %d %v, want no match", name, a.Kind(), ok)
		}
	}
}

// TestOffReceivers: a Crafting built with no world and persona is off too, and so are
// its handlers.
func TestOffReceivers(t *testing.T) {
	var off Crafting
	if off.Plays() || off.Busy() || off.Status(t0) != nil {
		t.Error("a Crafting with no world is on")
	}
	if req, owns := off.Want(t0); owns || !empty(req) {
		t.Errorf("Want = %+v %v, want none and not owned", req, owns)
	}
	off.HeardClan(botclient.CreatureSay{}, t0)
	off.HeardCraft(botclient.Tell{}, t0)
	off.CraftOrder(botclient.Tell{}, t0)
	off.CraftMessage(botclient.SystemMessage{}, t0)
	off.CraftMade(botclient.RecipeItemMakeInfo{}, t0)
	off.RecipeMessage(botclient.SystemMessage{}, t0)
	off.RecipePage(botclient.RecipeBookItemList{}, t0)
	off.LearnSent(Action{}, t0)
	off.CraftSent(Action{}, t0)
	off.AnnounceSent(Action{}, t0)
	off.Start(t0)
	off.Stop()
	for name, row := range map[string]func(time.Time) (Action, bool){"announce": off.Announce, "recipe": off.Recipe, "craft": off.Craft} {
		if a, ok := row(t0); ok || a.Kind() != botclient.ActHold {
			t.Errorf("%s of an off Crafting = %d %v, want no match", name, a.Kind(), ok)
		}
	}
}
