// Package classchange is the class master errand of the new brain
// (docs/new-brain.md sections 1 and 5; #1161): the port of botclient's
// classchange.go. It is rule "classchange" (D15): with the build's next
// profession due at the bot's level, the bot walks to a class master, talks to
// it, follows the page's link to the tier's menu and the menu's change_class
// link to the build's profession. The transfer's success is the new class in
// UserInfo; the server refuses a transfer in silence, so a bypass unanswered
// within errand.ReplyWait, a page with neither link, or a master not found ends
// the visit for the policy's RetryAfter. An Olympiad bot takes noblesse first
// (become_noble), once. The page's learn_skills link is never used: the bot
// pays SP at its trainer (D6).
//
// What it holds is the visit, the class it started at (a new class ends the
// wait of a visit that changed nothing), the menu and answer flags and the noble
// flags. The class change used to write the trainer's fields; it now emits the
// derived event facts.ClassChanged through Deps.Changed, and the trainer
// (training, a layer below this package, which cannot import it) takes it as its
// handler trainClassChanged.
//
// What it reads of the features above it is Hooks: NobleDue, the olympiad's;
// nil is the olympiad off and the answer is false. Olympiad reads NobleAsked
// back. Every exported method is safe on a nil receiver and answers as a feature
// that is off.
//
// Pacing: the rule returns one frame at a time, which the kernel's send paces:
// the legs and clicks of the visit the frame pacer (a visit spends at most the
// errand's visit clicks), the links the bypass gate, one at a time, each waiting
// for its answer. The brain's goroutine owns a ClassChange; the package starts
// none.
package classchange
