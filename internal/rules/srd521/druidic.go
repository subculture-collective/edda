package srd521

const DruidicLanguage = "Druidic"

// DruidicKnowledge derives a validated character's language without adding
// a new independent boolean grant. A Rogue can legitimately select Druidic.
func DruidicKnowledge(b *Build, sheet *CharacterSheet) (LanguageProvenance, bool) {
	if b == nil || sheet == nil || b.Features == nil || !b.Features.Entitled {
		return LanguageProvenance{}, false
	}
	if b.Class == "druid" && DruidLevel(sheet) >= 1 {
		return LanguageProvenance{DruidicLanguage, LanguageFromClass, DruidicSource}, true
	}
	if b.Class == "rogue" && b.Features.Language == DruidicLanguage {
		for _, g := range RogueLanguages(b.Features.Language) {
			if g.Language == DruidicLanguage {
				return g, true
			}
		}
	}
	return LanguageProvenance{}, false
}
