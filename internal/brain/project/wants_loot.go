package project

// LootWants reports whether template id is a drop-only ingredient of the open project (Hunt):
// the loot's Hooks.ProjectWants, which takes such an item before the rest of a corpse
// (#1555). One map read, as the loot asks for every queued item; the plan's replan refreshes
// the set. Off, or with no plan: false.
func (p *Project) LootWants(id int32) bool { return p.on() && p.hunt[id] }
