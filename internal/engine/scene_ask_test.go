package engine

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
)

func TestSceneSheetSpeaksInNamesAndReadsThemBack(t *testing.T) {
	here := []game.SceneOption{{ID: "g1", Label: "Goblin", Detail: "20 feet from you"}, {ID: "g2", Label: "Goblin"}, {ID: "me", Label: "Mira (you)"}}
	form := &game.SceneForm{Title: "Who is in the area", Help: "Say who stands in it.", StatBlocks: []string{"Commoner", "Goblin Warrior"}, Fields: []game.SceneField{
		{ID: "target", Player: true, Label: "Who hears it", Kind: game.SceneOne, Options: here[:2]},
		{ID: "inside", Label: "Creatures in the area", Kind: game.SceneMany, Options: here, Value: []string{"g2"}},
		// Another order, without the first Goblin: the names still match.
		{ID: "cover", Label: "Behind cover", Kind: game.SceneMany, Within: "inside", Options: here[1:]},
		{ID: "wind", Label: "A strong wind blows", Kind: game.SceneOne, Options: []game.SceneOption{{ID: "yes", Label: "Yes"}, {ID: "no", Label: "No"}}},
		{ID: "feet", Label: "Distance", Kind: game.SceneNumber, Min: 5, Max: 60},
		{ID: "block:g1", Label: "What the Goblin is", Kind: game.SceneText, Max: 60, StatBlock: true, When: &game.SceneWhen{Field: "inside", Option: "g1"}},
		{ID: "note", Label: "Note", Kind: game.SceneText, Max: 80, Optional: true},
		{ID: "empty", Label: "Objects", Kind: game.SceneMany},
	}}
	sheet := newSceneSheet(form, game.SceneAnswers{"target": {"g2"}})

	tool := sheet.tool()
	encoded, err := json.Marshal(tool.Parameters)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties map[string]struct {
			Type, Description           string
			Enum                        []string
			Items                       struct{ Enum []string }
			Minimum, Maximum, MaxLength int
		}
		Required []string
	}
	if err := json.Unmarshal(encoded, &schema); err != nil {
		t.Fatal(err)
	}
	names := []string{"Goblin", "Goblin (2)", "Mira (you)"}
	inside, cover, feet := schema.Properties["inside"], schema.Properties["cover"], schema.Properties["feet"]
	if len(schema.Properties) != 7 || inside.Type != "array" || !reflect.DeepEqual(inside.Items.Enum, names) || !reflect.DeepEqual(cover.Items.Enum, names[1:]) ||
		feet.Minimum != 5 || feet.Maximum != 60 || schema.Properties["note"].MaxLength != 80 || !reflect.DeepEqual(schema.Properties["wind"].Enum, []string{"Yes", "No"}) {
		t.Fatalf("schema: %s", encoded)
	}
	if want := []string{"inside", "cover", "wind", "feet", "empty"}; !reflect.DeepEqual(schema.Required, want) {
		t.Fatalf("required %v", schema.Required)
	}
	for key := range schema.Properties {
		if !regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,64}$`).MatchString(key) {
			t.Fatalf("a provider refuses the property %q", key)
		}
	}
	if d := schema.Properties["block_g1"].Description; !strings.Contains(d, "Answer this if you choose Goblin for inside") {
		t.Fatalf("condition: %s", d)
	}

	question := sheet.question([]string{"A fight is on, round 2."}, "Catch both of them.")
	for _, want := range []string{"Options: Goblin (20 feet from you); Goblin (2); Mira (you). Until now: Goblin (2).", "Stat blocks: Commoner, Goblin Warrior.", "- A fight is on, round 2.", "- Who hears it: Goblin (2)\n", "- What the player is trying to do: Catch both of them.", "give an empty list"} {
		if !strings.Contains(question, want) {
			t.Fatalf("missing %q:\n%s", want, question)
		}
	}

	var arguments map[string]any
	if err := json.Unmarshal([]byte(`{"target":"Goblin","inside":["Goblin","goblin","Mira (you)"],"cover":["Goblin (2)","Mira (you)"],"wind":false,"feet":25,"block_g1":"Goblin Warrior","note":null,"empty":[],"extra":1}`), &arguments); err != nil {
		t.Fatal(err)
	}
	got := sheet.values(arguments)
	want := game.SceneAnswers{"target": {"g2"}, "inside": {"g1", "me"}, "cover": {"me"}, "wind": {"no"}, "feet": {"25"}, "block:g1": {"Goblin Warrior"}, "note": {}, "empty": {}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("values %v", got)
	}
	if _, err := form.Answer(got); err != nil {
		t.Fatal(err)
	}
	// What isn't on offer comes back with a reason the storyteller can use.
	arguments["inside"] = "Dragon"
	if _, err := form.Answer(sheet.values(arguments)); err == nil || !strings.Contains(err.Error(), "Creatures in the area: choose only from the offered list") {
		t.Fatalf("invented creature: %v", err)
	}
	arguments["inside"], arguments["feet"] = []any{}, 12.5
	if _, err := form.Answer(sheet.values(arguments)); err == nil {
		t.Fatal("half a foot was accepted")
	}
}
