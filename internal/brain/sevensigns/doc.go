// Package sevensigns is the Seven Signs member errand of the new brain
// (docs/new-brain.md sections 1 and 5; #1161): the port of botclient's
// sevensigns.go and sevensigns_priest.go (D43, X18, X19). A bot named in
// Persona.SevenSigns.Members and past its first profession walks to a Dusk
// Priestess, reads her pages (the period, its membership, the seals Dusk holds)
// and, in the competition, signs up with the Revolutionaries of Dusk; what it
// read opens the dungeons its membership allows (Enters, Farms: what the
// gatekeeper trip and the spots read). In a validation Dusk won the visit goes on
// to the priest stop: the seal stones turned into Ancient Adena and CP Potions
// bought with it from her multisell 500 (sevensigns_priest.go).
//
// The feature is rule "signs", the handlers of the priest's page, of the
// multisell list pages, of the inventory changes and the system messages that
// answer the stop's choices, and the sent hook of the visit's clicks, links and
// choices. It sets the hooks of the trip (SignsEnters, SignsRefused) and of the
// spots (SignsFarms) in the kernel's entry. It has no Hooks of its own: it reads
// the CP stock of pvp and the supply floor of shop, both below it, and its Visitor
// takes the party's leash from the party feature when that is wired
// (errand.Config.Party), nil until then.
//
// It holds no errand of the kernel's list: the present brain counts the visit in
// no errand list (party's onErrand, townErrandUp, townVisits and endOwnVisits do
// not name it), so the status shows it through the last rule only. The server is
// the only record of the membership: after a restart the bot reads it from a
// priest's page again. docs/new-brain/sevensigns.md has the note.
//
// Pacing: the rule returns one frame at a time, which the kernel's send paces: the
// legs and clicks of the visit the frame pacer (a visit sends at most signsBypasses
// links), the links the bypass gate, a MultiSellChoose the multisell gate. The
// goroutine that owns a SevenSigns is the brain's; the package starts none. Every
// exported method is safe on a nil receiver and answers as a feature that is off.
package sevensigns
