package project

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// open is a rig whose open project is recipe, carrying items.
func open(t *testing.T, recipe, product int32, mod func(*botclient.Persona), items ...botclient.Item) *rig {
	t.Helper()
	return newRig(t, &botclient.Project{Recipe: recipe, Product: product, Started: t0}, mod, items...)
}

func templatesOf(rows []Row) []int32 {
	var out []int32
	for _, r := range rows {
		out = append(out, r.TemplateID)
	}
	return out
}

// TestKeeps is what the open project keeps: its scroll and every material of its chain's steps, the
// intermediate ones too, no adena and no product; nothing with no project or the option off.
func TestKeeps(t *testing.T) {
	r := open(t, rProd, prod, nil)
	for id, want := range map[int32]bool{scProd: true, matA: true, matB: true, mid: true, gem: true, prod: false, 57: false, shirt: false} {
		if r.pj.Keeps(id) != want || r.pj.KeepSet()[id] != want {
			t.Errorf("Keeps(%d) = %v, KeepSet %v, want %v", id, r.pj.Keeps(id), r.pj.KeepSet()[id], want)
		}
	}
	if len(r.pj.KeepSet()) != 5 {
		t.Errorf("KeepSet %v, want the scroll and four materials", r.pj.KeepSet())
	}
	set := r.pj.KeepSet()
	r.pj.keep[prod] = true
	if !r.pj.KeepSet()[prod] || len(set) != len(r.pj.KeepSet()) {
		t.Error("the keep set is built again while its recipe is the same")
	}
	none := newRig(t, nil, nil)
	if none.pj.Keeps(matA) || none.pj.KeepSet() != nil {
		t.Error("a bot with no project keeps its chain")
	}
	off := open(t, rProd, prod, func(p *botclient.Persona) { p.Project.Enabled = false })
	if off.pj.Keeps(matA) || off.pj.KeepSet() != nil {
		t.Error("a bot with the option off keeps the chain of its kept project")
	}
}

// TestCarriedStock is the movable carried stock: the kept templates, by object, but equipped,
// augmented, quest stacks and what the bot keeps for its own use (the shop's uses).
func TestCarriedStock(t *testing.T) {
	aug := stack(12, gem, 2)
	aug.Augmentation = 5
	quest := stack(13, mid, 1)
	quest.SubCategory = botclient.SubCategoryQuest
	worn := stack(11, matA, 1)
	worn.Equipped = true
	r := open(t, rProd, prod, func(p *botclient.Persona) { p.Potions = []int32{matB} },
		scrollOf(15, scProd), stack(10, matA, 3), worn, aug, quest, stack(14, matB, 1), stack(16, shirt, 1))
	rows := r.pj.carriedStock()
	if got, want := templatesOf(rows), []int32{matA, scProd}; !slices.Equal(got, want) || rows[0].Count != 3 || rows[0].Object != 10 {
		t.Fatalf("carried stock %+v, want the three matA of object 10 then the scroll", rows)
	}
}

// TestComplete reports whether the stock, carried and stored, covers the chain with the scroll in it.
func TestComplete(t *testing.T) {
	chain := []botclient.Item{stack(10, matA, 1), stack(11, matB, 1), stack(12, gem, 2)}
	tests := []struct {
		name  string
		mod   func(*botclient.Persona)
		items []botclient.Item
		store []botclient.WarehouseItem
		know  bool
		want  bool
	}{
		{name: "all carried", items: append([]botclient.Item{scrollOf(15, scProd)}, chain...), want: true},
		{name: "a gem short", items: []botclient.Item{scrollOf(15, scProd), stack(10, matA, 1), stack(11, matB, 1), stack(12, gem, 1)}},
		{name: "no scroll", items: chain},
		{name: "the scroll and a gem stored", know: true, items: []botclient.Item{stack(10, matA, 1), stack(11, matB, 1), stack(12, gem, 1)}, store: []botclient.WarehouseItem{stored(900, scProd, 1), stored(901, gem, 1)}, want: true},
		{name: "stored but the warehouse unknown", items: chain},
		{name: "the option off", mod: func(p *botclient.Persona) { p.Project.Enabled = false }, items: append([]botclient.Item{scrollOf(15, scProd)}, chain...)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := open(t, rProd, prod, tt.mod, tt.items...)
			if tt.know {
				r.know(tt.store...)
			}
			if got := r.pj.Complete(); got != tt.want {
				t.Fatalf("Complete = %v, want %v", got, tt.want)
			}
		})
	}
	if newRig(t, nil, nil, scrollOf(15, scProd)).pj.Complete() {
		t.Error("a bot with no open project has a complete one")
	}
}

// TestInspection shows the open project: the scroll, the materials the chain takes or lacks with the
// stock of each, and whether it is complete; the bare project while the option is off; none for none.
func TestInspection(t *testing.T) {
	r := open(t, rProd, prod, nil, scrollOf(15, scProd), stack(10, matA, 1), stack(12, gem, 2))
	r.tick(at(time.Second))
	got, ok := r.pj.Inspection()
	if !ok || got.Recipe != rProd || got.Product != prod || got.Scroll != scProd || got.Complete || got.MaxAge != r.p.Project.MaxAge {
		t.Fatalf("inspection %+v %v, want the margin project incomplete", got, ok)
	}
	want := []botclient.ProjectMaterial{{TemplateID: scProd, Need: 1, Stock: 1}, {TemplateID: matA, Need: 1, Stock: 1}, {TemplateID: matB, Need: 1}, {TemplateID: gem, Need: 2, Stock: 2}}
	if !slices.Equal(got.Materials, want) {
		t.Errorf("materials %+v, want %+v", got.Materials, want)
	}
	r.carry(scrollOf(15, scProd), stack(10, matA, 1), stack(11, matB, 1), stack(12, gem, 2))
	if got, _ := r.pj.Inspection(); !got.Complete {
		t.Error("the stock covers the chain but the inspection is incomplete")
	}
	r.p.Project.Enabled = false
	if got, ok := r.pj.Inspection(); !ok || got.Scroll != 0 || got.Materials != nil || got.Complete || got.Recipe != rProd {
		t.Errorf("inspection %+v %v with the option off, want the bare project", got, ok)
	}
	if _, ok := newRig(t, nil, nil).pj.Inspection(); ok {
		t.Error("a bot with no project has an inspection")
	}
	r.book.SetOpen(botclient.Project{Recipe: 999999, Product: 1})
	r.p.Project.Enabled = true
	if got, ok := r.pj.Inspection(); !ok || got.Materials != nil {
		t.Errorf("inspection %+v %v for a recipe the chain does not plan, want the project with no materials", got, ok)
	}
}
