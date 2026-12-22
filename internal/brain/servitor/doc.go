// Package servitor is the servitor feature of the new brain (docs/new-brain.md
// sections 1, 4 and 5; docs/servitors.md; #1157), the port of botclient's
// servitor_orders.go, servitor_upkeep.go and servitor_model.go and the rules
// "servitor" and "summon" of rules.go: the summon out of combat, the Servitor
// Heal, the orders that send the servitor onto the bot's target and recall it,
// the guard that orders it onto a monster hitting the bot or it, the servitor
// buffs, the upkeep the lifetime asks for and the servitor the spot model
// counts as the bot's second attacker. It is layer 3 of the feature tree,
// after view, combat, spots and rest, and imports botclient only through its
// exported surface (#1152).
//
// A Servitor is owned by the brain's goroutine, like the world it reads. It
// starts no goroutine and sends nothing itself: every decision returns the
// one frame it asks for and the kernel's one send (the frame pacer and the
// writer) sends it, then tells the Servitor through OrderSent and UpkeepSent.
// What bounds each sender: the orders (RequestActionUse 22 and 23) have no
// server gate, so the connection's frame bucket and servitorOrderRetry bound
// them (one attack order per target per retry, one stop per give-up, a hold
// after the server's refusal); the summon cast is bound by summonRetry on top
// of the skill's own reuse; the heal and the buffs by the one cast in flight,
// the skill's reuse and, for a buff, buffRetry.
//
// The features above it need nothing to be set on it: every call the present
// brain makes goes down, to combat, spots, rest or view, so there is no Hooks.
// What it sets on the features below it, the kernel wires in
// internal/brain/feature_servitor.go: combat's ServitorOrder, ServitorLeading
// and ServitorStop, and spots' Servitor (Model). What the features above read
// of it: UpkeepBlocks and FreshPull (farming), Buff (the rebuff row), Life
// (the shop's reagent count) and Ready (the summon skill level the gate
// opened).
//
// Every exported method is safe on a nil receiver and answers as a feature
// that is off: no order, no summon, no model, no block.
package servitor
