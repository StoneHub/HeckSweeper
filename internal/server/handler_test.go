package server

import "testing"

func TestGuestsWithoutAKeyAreDifferentPlayers(t *testing.T) {
	if a, b := playerIDFor(nil, "anna"), playerIDFor(nil, "ben"); a == b {
		t.Fatalf("both are %q, so they would share one daily score", a)
	}
	if id := playerIDFor(nil, ""); id != "anon" {
		t.Fatalf("nameless guest is %q", id)
	}
}
