package status

import (
	"cmp"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// buildStatus is bd's BuildStatus; its slices are its own, since a published
// Status is shared.
func buildStatus(bd botclient.Build) *botclient.BuildStatus {
	k := &bd.Kit
	v := &botclient.BuildStatus{Role: bd.Role, Branch: bd.Branch, Skills: slices.Clone(k.Skills)}
	for _, s := range k.Rotation {
		v.Rotation = append(v.Rotation, s.Skill)
	}
	for _, s := range k.Buffs {
		v.Buffs = append(v.Buffs, s.Skill)
	}
	for _, s := range k.Heals {
		v.Heals = append(v.Heals, s.Skill)
	}
	for _, s := range k.Toggles {
		v.Toggles = append(v.Toggles, s.Skill)
	}
	return v
}

// sightedPlayers lists the named players of objs, sorted by name then object
// id, in a new slice: the snapshot is immutable once published.
func sightedPlayers(objs map[int32]*botclient.Object) []botclient.SightedPlayer {
	var out []botclient.SightedPlayer
	for id, o := range objs {
		if o.Kind == botclient.KindPlayer && o.Name != "" {
			out = append(out, botclient.SightedPlayer{ObjectID: id, Name: o.Name})
		}
	}
	slices.SortFunc(out, func(a, b botclient.SightedPlayer) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ObjectID, b.ObjectID))
	})
	return out
}

// townZones are the town zones of the travel map, none without one.
func (s *Status) townZones() []datapack.Zone {
	if s.cfg.Travel == nil {
		return nil
	}
	return s.cfg.Travel.Zones().Towns
}
