package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// requireHTML stops the start of a process given -datapack dir when the
// datapack's html directory is not beside dir. The loaders read the dialog
// pages from filepath.Join(dir, "..", "html") (datapack.Load), and without
// them no multisell list is reachable: the shadow rental and the exchange
// have no source and the bots play without them, silently (#776, docs/home.md).
// It is checked here, where the flag is read, not in datapack.Load: tests
// and the e2e stack load datapacks without pages.
func requireHTML(dir string) error {
	html := filepath.Join(dir, "..", "html")
	if abs, err := filepath.Abs(html); err == nil {
		html = abs
	}
	fi, err := os.Stat(html)
	if err != nil {
		return fmt.Errorf("-datapack %s: the dialog pages are missing: no html directory at %s (copy the server's data/html beside the datapack's xml directory, docs/home.md): %w", dir, html, err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("-datapack %s: %s is not a directory (the dialog pages belong in an html directory beside the datapack's xml directory, docs/home.md)", dir, html)
	}
	return nil
}
