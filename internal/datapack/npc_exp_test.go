package datapack

import (
	"encoding/xml"
	"strings"
	"testing"
)

// TestNPCExp checks the kill exp buildNPC reads (exp, server data/xml/npc.go
// RewardExp): 0 when absent, a mangled value failing the template, and a
// spot's monster carrying it (#1007).
func TestNPCExp(t *testing.T) {
	tests := []struct {
		name    string
		sets    string
		want    float64
		wantErr string
	}{
		{name: "exp", sets: `exp=1234.5`, want: 1234.5},
		{name: "absent", sets: ``},
		{name: "mangled", sets: `exp=lots`, wantErr: "exp"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			el := npcElement{Attrs: []xml.Attr{
				{Name: xml.Name{Local: "id"}, Value: "20093"},
				{Name: xml.Name{Local: "name"}, Value: "Orc"},
				{Name: xml.Name{Local: "type"}, Value: "Monster"},
			}}
			for _, kv := range strings.Fields(tt.sets) {
				k, v, _ := strings.Cut(kv, "=")
				el.Sets = append(el.Sets, setElement{Name: k, Val: v})
			}
			npc, err := buildNPC(el)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("buildNPC error = %v, want one naming %s", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("buildNPC: %v", err)
			}
			if npc.Exp != tt.want {
				t.Fatalf("Exp = %v, want %v", npc.Exp, tt.want)
			}
		})
	}

	square := &Territory{Name: "sq", MinZ: -3500, MaxZ: -3000, Nodes: []Point{{0, 0}, {1000, 0}, {1000, 1000}, {0, 1000}}}
	d := &Datapack{
		NPCs:      map[int32]NPC{20001: {ID: 20001, Type: "Monster", Level: 3, Exp: 45}},
		Spawnlist: &Spawnlist{Makers: []*Maker{{Name: "m", Territories: []*Territory{square}, Spawns: []Spawn{{NPCID: 20001, Total: 4}}}}},
	}
	got := d.Spots()
	if len(got) != 1 || len(got[0].Monsters) != 1 || got[0].Monsters[0].Exp != 45 {
		t.Fatalf("Spots = %+v, want one monster of exp 45", got)
	}
}
