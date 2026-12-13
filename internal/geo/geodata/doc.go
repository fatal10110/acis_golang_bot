// Package geodata reads what tells the bot which geodata to open: the
// region list and engine options of a copy of the server's
// geoengine.properties, and the doors of doors.xml. The region files, the
// memory-mapped region cache and the engine those regions are served by are
// the server's shared module's; Open is its cache loader, with the bot's
// advice on how to build the cache.
package geodata
