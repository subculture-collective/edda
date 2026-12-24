package game

import (
	"errors"
	"strings"
	"testing"
)

func fieldIDs(fields []SceneField) string {
	var ids []string
	for _, f := range fields {
		ids = append(ids, f.ID)
	}
	return strings.Join(ids, " ")
}

// What the player answers decides what is left for the storyteller.
func TestStoryFieldsFollowThePlayersAnswers(t *testing.T) {
	pick := func(ids ...string) (out []SceneOption) {
		for _, id := range ids {
			out = append(out, SceneOption{ID: id, Label: id})
		}
		return out
	}
	form := SceneForm{Fields: []SceneField{
		{ID: "to", Kind: SceneOne, Player: true, Options: pick("inn", travelOther)},
		{ID: "what", Kind: SceneText, Player: true, Max: 40, When: &SceneWhen{Field: "to", Option: travelOther}},
		{ID: "who", Kind: SceneMany, Player: true, Options: pick("ash", "bo", "cy")},
		{ID: "near", Kind: SceneMany, Within: "who", Options: pick("bo", "cy")},
		{ID: "possible", Kind: SceneOne, Options: yesNo()},
		{ID: "why", Kind: SceneText, Max: 40, When: &SceneWhen{Field: "possible", Option: no}},
		{ID: "place", Kind: SceneText, Max: 40, When: &SceneWhen{Field: "to", Option: travelOther}},
	}}
	form.own = func(v SceneAnswers) error {
		if len(v["who"]) > 2 {
			return errors.New("too many")
		}
		return nil
	}
	own, err := form.PlayerAnswers(SceneAnswers{"to": {"inn"}, "what": {"left over from before"}, "who": {"ash"}})
	if err != nil || len(own["what"]) != 0 {
		t.Fatalf("own answers %v %v", own, err)
	}
	if got := fieldIDs(form.StoryFields(own)); got != "possible why" {
		t.Errorf("for a known place and a ready companion: %s", got)
	}
	own, err = form.PlayerAnswers(SceneAnswers{"to": {travelOther}, "what": {"The old mill"}, "who": {"ash", "cy"}})
	if err != nil {
		t.Fatal(err)
	}
	left := form.StoryFields(own)
	if got := fieldIDs(left); got != "near possible why place" {
		t.Fatalf("for a new place: %s", got)
	}
	if near := left[0]; near.Within != "" || len(near.Options) != 1 || near.Options[0].ID != "cy" {
		t.Errorf("who the storyteller speaks for: %+v", near)
	}
	if left[2].When == nil || left[3].When != nil {
		t.Errorf("only a condition the player's answer meets goes away: %+v %+v", left[2].When, left[3].When)
	}
	if form.Fields[3].Within != "who" || len(form.Fields[3].Options) != 2 || form.Fields[6].When == nil {
		t.Error("the form itself changed")
	}
	if _, err := form.PlayerAnswers(SceneAnswers{"to": {travelOther}, "who": {"ash"}}); err == nil {
		t.Error("another place needs words")
	}
	if _, err := form.PlayerAnswers(SceneAnswers{"to": {"inn"}, "who": {"ash", "bo", "cy"}}); err == nil || err.Error() != "too many" {
		t.Errorf("the form's own check: %v", err)
	}
}
