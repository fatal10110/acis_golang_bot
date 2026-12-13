// Package mmap maps a file read-only, for the cache the bot's own code reads
// in place: the nav cache (the shared loader maps the geodata cache itself).
// Nothing it maps is ever written, so a mapping is shared with the page
// cache.
package mmap
