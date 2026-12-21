package engine

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"github.com/google/uuid"
)

func TestBookStudyReviewKeepsIDsPrivateAndRejectsChangedChoices(t *testing.T) {
	base := BookStudyReview{
		campaign: uuid.New(), owner: uuid.New(), actor: uuid.New(), prior: uuid.New(), actorName: "Mira",
		updated: time.Now(),
		books:   []reviewableBook{{item: uuid.New(), purchase: uuid.New(), name: "Book"}},
	}
	if actor, titles, replaces := base.Options(); actor != "Mira" || !replaces || !slices.Equal(titles, []string{"Book"}) {
		t.Fatalf("unexpected review display: %q %v %v", actor, titles, replaces)
	}
	if raw, err := json.Marshal(&base); err != nil || string(raw) != "{}" {
		t.Fatalf("opaque review accidentally exports data: %s (%v)", raw, err)
	}
	fresh := base
	if !base.Matches(&fresh, 1) || base.Matches(nil, 1) || base.Matches(&fresh, 0) || base.Matches(&fresh, 2) {
		t.Fatal("unexpected exact-slot matching behavior")
	}
	for _, change := range []func(*BookStudyReview){
		func(r *BookStudyReview) { r.actor = uuid.New() },
		func(r *BookStudyReview) { r.owner = uuid.New() },
		func(r *BookStudyReview) { r.campaign = uuid.New() },
		func(r *BookStudyReview) { r.prior = uuid.Nil },
		func(r *BookStudyReview) { r.updated = r.updated.Add(time.Microsecond) },
		func(r *BookStudyReview) { r.books[0].item = uuid.New() },
		func(r *BookStudyReview) { r.books[0].purchase = uuid.New() },
	} {
		fresh = base
		fresh.books = slices.Clone(base.books)
		change(&fresh)
		if base.Matches(&fresh, 1) {
			t.Fatal("changed scope, version or exact book accepted")
		}
	}
}

func TestBookPriorMarkerDistinguishesMissingAndInvalid(t *testing.T) {
	pc := domain.PlayerCharacter{ID: uuid.New(), Stats: []byte("{}")}
	if id, err := bookPriorMarker(pc); err != nil || id != uuid.Nil {
		t.Fatalf("no saved ruling should be accepted as absence: id=%s err=%v", id, err)
	}
	for _, invalid := range []string{
		`{"srd521_book_check":null}`, `{"srd521_book_check":{}}`, `{"srd521_book_check":[]}`,
	} {
		pc.Stats = []byte(invalid)
		if _, err := bookPriorMarker(pc); err == nil {
			t.Fatalf("malformed pending ruling treated as absence: %s", invalid)
		}
	}
}
