package game

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestSendingChoiceAndContact(t *testing.T) {
	yes, no := true, false
	contact := SendingContact{Recipient: uuid.New(), Met: &yes, SamePlane: &yes, Recognizes: &no}
	if !contact.Valid() || !ValidSending(strings.TrimSpace(strings.Repeat("word ", 25))) || ValidSending(strings.TrimSpace(strings.Repeat("word ", 26))) {
		t.Fatal("invalid met contact or word limit")
	}
	contact.Met = &no
	if contact.Valid() {
		t.Fatal("unknown creature accepted without a witness")
	}
	contact.Witness, contact.WitnessMet, contact.Described = uuid.New(), &yes, &yes
	if !contact.Valid() {
		t.Fatal("direct firsthand account rejected")
	}
	contact.WitnessMet = &no
	if contact.Valid() {
		t.Fatal("hearsay accepted")
	}
}
