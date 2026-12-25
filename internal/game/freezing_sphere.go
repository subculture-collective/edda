package game

const (
	fieldWater    = "water"
	fieldSwimming = "swimming"
)

// waterFields ask whether a Freezing Sphere strikes a body of water, and who the ice traps.
func waterFields(creatures []SceneOption, r AreaRuling) []SceneField {
	return []SceneField{
		{ID: fieldWater, Label: "The globe strikes a body of water", Kind: SceneOne, Options: yesNo(), Value: []string{yesOr(r.Water)}},
		{ID: fieldSwimming, Within: fieldInside, When: &SceneWhen{Field: fieldWater, Option: yes}, Label: "Swimming on the surface where it freezes, a 30-foot square (not underwater)", Kind: SceneMany, Options: creatures, Value: idStrings(r.Swimming)},
	}
}

// waterText says what the ruling on the water was.
func waterText(creatures []SceneOption, r AreaRuling) string {
	text := " The globe strikes water"
	if len(r.Swimming) > 0 {
		text += ", and " + areaNames(creatures, r.Swimming, "swim") + " on the surface that freezes"
	}
	return text + "."
}

// waterOption tells the player what the ice would do.
func (a *CohortArea) waterOption() string {
	if a == nil || !a.Ruling.Water {
		return ""
	}
	var names []string
	for _, c := range a.Creatures {
		for _, id := range a.Ruling.Swimming {
			if c.ID == id {
				names = append(names, c.Name)
			}
		}
	}
	text := "The globe strikes water, which freezes 6 inches deep over a 30-foot square for 1 minute."
	if len(names) > 0 {
		text += " The ice traps " + joinNames(names) + "."
	}
	return text
}
