// Package facts holds the values the new brain's features share: the facts a
// feature publishes for anyone to read, the derived events one feature
// emits for another to handle, and the type of the kernel's per-event
// record (docs/new-brain.md section 1, NB5).
//
// It is values only, with no behavior beyond reading them, and it imports
// internal/botclient alone. Every type is useful as its zero value: a fact of
// a feature that is off is its zero value (docs/new-brain.md, "A feature that
// is off"), and a derived event nobody handles is dropped.
package facts
