package datapack

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLoadMultisellsRejectsHashedNames checks the two directories whose
// files cannot be told apart by the hash the server's table keys them with.
func TestLoadMultisellsRejectsHashedNames(t *testing.T) {
	const body = `<list><item><ingredient id="57" count="1"/><production id="1" count="1"/></item></list>`
	tests := []struct {
		name  string
		files []string
		want  string
	}{
		// "Aa" and "BB" hash alike, so the table keeps one list for two files.
		{"two names of one hash", []string{"Aa.xml", "BB.xml"}, "2 multisell files make 1 lists"},
		// The server strips the unescaped pattern ".xml", which matches
		// "axml" too: this file's list is keyed by the empty name.
		{"a name the server keys differently", []string{"axml.xml"}, "no list of this name's hash"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, file := range tt.files {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, err := LoadMultisells(dir)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("LoadMultisells error = %v, want one saying %q", err, tt.want)
			}
		})
	}
}
