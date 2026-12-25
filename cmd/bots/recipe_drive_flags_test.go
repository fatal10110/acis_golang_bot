package main

import (
	"io"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// TestRecipeDriveFlag (#1552): -recipe-drive parses on `bots ui` and `bots swarm`, defaults to 0 (the
// drive off), carries into the party policy's Drive, and a number below 0 or past
// botparty.DriveBotsLimit is refused with the flag named.
func TestRecipeDriveFlag(t *testing.T) {
	parsers := map[string]struct {
		base  []string
		parse func([]string) (partyOptions, error)
	}{
		"ui": {[]string{"-secret-file", "s"}, func(a []string) (partyOptions, error) {
			o, err := parseUIFlags(a, io.Discard)
			return o.party, err
		}},
		"swarm": {[]string{"-secret-file", "s", "-prefix", "hz", "-bots", "3"}, func(a []string) (partyOptions, error) {
			o, err := parseSwarmFlags(a, io.Discard)
			return o.party, err
		}},
	}
	tests := []struct {
		name    string
		args    []string
		want    int
		wantErr string
	}{
		{"default: off", nil, 0, ""},
		{"six bots", []string{"-recipe-drive", "6"}, 6, ""},
		{"the limit", []string{"-recipe-drive", "1000"}, 1000, ""},
		{"negative", []string{"-recipe-drive", "-1"}, 0, "-recipe-drive"},
		{"past the limit", []string{"-recipe-drive", "1001"}, 0, "-recipe-drive"},
		{"not a number", []string{"-recipe-drive", "all"}, 0, "recipe-drive"},
	}
	for cmd, p := range parsers {
		for _, tt := range tests {
			t.Run(cmd+" "+tt.name, func(t *testing.T) {
				o, err := p.parse(append(append([]string{}, p.base...), tt.args...))
				if tt.wantErr != "" {
					if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
						t.Fatalf("err = %v, want %q", err, tt.wantErr)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if got := o.policy().Drive; got != (botparty.Drive{Bots: tt.want}) {
					t.Fatalf("policy drive %+v, want %d bots", got, tt.want)
				}
			})
		}
	}
}
