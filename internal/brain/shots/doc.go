// Package shots is the shots feature of the new brain (docs/new-brain.md
// section 1): the rule "shots", which turns the auto use of the shot the
// wielded weapon charges on and every other off, and the model of which shots
// a weapon charges, where the bot gets them and how many it carries for a trip.
//
// The shot items a weapon charges, the one the bot buys for it and the weapons
// the shots are bought for are one fact (the present shotsFor, buyShot and
// shotWeapons): the use meter reads them through its hook, and the features
// above (the shop, the gear errand, the market) call the exports down. The rule
// is bound by the server's own handler of RequestAutoSoulShot: one request per
// template per change of what the bot wants, repeated only after view.ShotRetry,
// and the frame pacer bounds the rest.
//
// The brain's goroutine owns a Shots; nothing here starts a goroutine, and time
// comes from the events' injected clock.
package shots
