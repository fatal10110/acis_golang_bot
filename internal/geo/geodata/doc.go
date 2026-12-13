// Package geodata finds, reads and caches the geodata region files the
// server boots from: the geodata directory, the region list of
// geoengine.properties, the L2OFF and L2J region file names, and the
// memory-mapped region cache. The engine those regions are served by is the
// server's shared one; this loader stays the bot's until the shared one can
// open a cache without rebuilding it or reading it onto the heap
// (fatal10110/acis_golang#5726).
package geodata
