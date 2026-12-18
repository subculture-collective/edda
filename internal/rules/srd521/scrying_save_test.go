package srd521

import (
	"github.com/google/uuid"
	"testing"
)

func TestScryingSourceModifiers(t *testing.T) {
	for know, k := range map[string]int{"secondhand": 5, "firsthand": 0, "extensive": -5} {
		for connection, c := range map[string]int{"none": 0, "likeness": -2, "possession": -4, "body-part": -10} {
			r := ScryingRuling{Knowledge: know, Connection: connection}
			if connection != "none" {
				r.ConnectionItem = uuid.New()
			}
			if m, ok := r.Modifier(); !ok || m != k+c {
				t.Fatalf("%s %s: %d", know, connection, m)
			}
		}
	}
}
