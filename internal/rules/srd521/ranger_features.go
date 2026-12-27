package srd521

import (
	"fmt"
	"slices"
)

// The isolated Ranger's Favored Enemy, Deft Explorer languages, Relentless
// Hunter, Nature's Veil, Feral Senses and the Hunter's Defensive Tactics and
// Superior Hunter's Defense (SRD 5.2.1 PDF pp. 57-61; adapted, see
// Attribution). Each follows the Ranger's own class level, never the total
// character level, and an unchosen Hunter and the unchosen Defensive Tactics
// option grant nothing. Only the isolated fixtures hold them: no player can
// reach them, and they grant no production eligibility.
const (
	FeatureFavoredEnemy           = "favored-enemy"
	FeatureRelentlessHunter       = "relentless-hunter"
	FeatureNaturesVeil            = "natures-veil"
	FeatureFeralSenses            = "feral-senses"
	FeatureEscapeTheHorde         = "escape-the-horde"
	FeatureMultiattackDefense     = "multiattack-defense"
	FeatureSuperiorHuntersDefense = "superior-hunters-defense"

	// CohortFavoredEnemy casts Hunter's Mark at level 1 with no spell slot by
	// spending one Favored Enemy use.
	CohortFavoredEnemy = "favored-enemy"
	// BlindsightSense is the sheet sense ID of Blindsight.
	BlindsightSense = "blindsight"

	FavoredEnemyLevel     = 1
	DeftExplorerLanguages = 2
	DefensiveTacticsLevel = 7
	RelentlessHunterLevel = 13
	NaturesVeilLevel      = 14
	SuperiorDefenseLevel  = 15
	FeralSensesLevel      = 18
	// FeralSensesFeet is the range of Feral Senses' Blindsight.
	FeralSensesFeet = 30

	favoredEnemySource     = prefix + "ranger/favored-enemy"
	relentlessHunterSource = prefix + "ranger/relentless-hunter"
	naturesVeilSource      = prefix + "ranger/natures-veil"
	feralSensesSource      = prefix + "ranger/feral-senses"
	escapeTheHordeSource   = subclassCatalogue + "prerequisite/ranger/hunter/escape-the-horde"
	multiattackSource      = subclassCatalogue + "prerequisite/ranger/hunter/multiattack-defense"
	superiorDefenseSource  = subclassCatalogue + "feature/ranger/hunter/superior-hunters-defense"
	defensiveTacticsLabel  = "Defensive Tactics"

	// EscapeTheHordeDisadvantage and MultiattackDefenseDisadvantage label the
	// Disadvantage the two Defensive Tactics options give a foe's attack roll.
	EscapeTheHordeDisadvantage     = "Escape the Horde: Opportunity Attacks against you have Disadvantage"
	MultiattackDefenseDisadvantage = "Multiattack Defense: this creature already hit you this turn"
)

// FavoredEnemyUses is the Favored Enemy column of the Ranger table: 2 uses,
// 3 from level 5, 4 from 9, 5 from 13 and 6 from 17 (PDF p. 58).
func FavoredEnemyUses(level int) int {
	switch {
	case level >= 17:
		return 6
	case level >= 13:
		return 5
	case level >= 9:
		return 4
	case level >= 5:
		return 3
	case level >= FavoredEnemyLevel:
		return 2
	}
	return 0
}

// RangerCohortLevel is the Ranger level of a sheet that casts as a Ranger
// (the spell cohort Ranger or the class feature Ranger with the cast
// entitlement), or 0.
func RangerCohortLevel(sheet *CharacterSheet) int {
	if IsClassFeatureFixture(sheet) && sheet.Spellcasting != nil {
		return fixtureClassLevel(sheet, "ranger")
	}
	if CohortClass(sheet) != "ranger" {
		return 0
	}
	var level int
	if _, err := fmt.Sscanf(sheet.Scope, "ranger-%d-", &level); err != nil {
		return 0
	}
	return level
}

// favoredEnemyCaster reports a stored spell cohort Ranger.
func favoredEnemyCaster(b *Build) bool {
	return b != nil && b.Is("ranger") && isCohortBuild(b)
}

// FavoredEnemyReason names why the Ranger of class level can't cast spell
// with a Favored Enemy use at slot, or "". Favored Enemy casts only Hunter's
// Mark, always at level 1 (never upcast), with one use and no slot.
func FavoredEnemyReason(b *Build, level int, spell CohortSpell, slot int) string {
	switch {
	case !favoredEnemyCaster(b) || level < FavoredEnemyLevel:
		return "Favored Enemy needs a Ranger."
	case spell.ID != HuntersMarkSpell:
		return "Favored Enemy casts only Hunter's Mark without a slot."
	case slot != spell.Level:
		return fmt.Sprintf("Favored Enemy casts %s at level %d only; cast it at a higher level with a slot instead.", spell.Label, spell.Level)
	case b.Casting.SpellCohort.FavoredEnemySpent >= FavoredEnemyUses(level):
		return "No Favored Enemy use remains; a Long Rest restores them."
	}
	return ""
}

// RecoverFavoredEnemy restores every Favored Enemy use from a completed Long
// Rest's event and reports what changed. A Short Rest, a preview, an unknown
// event and a Ranger with every use left recover nothing.
func RecoverFavoredEnemy(b *Build, level int, event *RechargeEvent) *ResourceChange {
	if !favoredEnemyCaster(b) || event == nil || event.Event != LongRestCompleted || b.Casting.SpellCohort.FavoredEnemySpent == 0 {
		return nil
	}
	maximum := FavoredEnemyUses(level)
	before := max(0, maximum-b.Casting.SpellCohort.FavoredEnemySpent)
	b.Casting.SpellCohort.FavoredEnemySpent = 0
	return &ResourceChange{ID: FeatureFavoredEnemy, Label: "Favored Enemy", Before: before, After: maximum}
}

// validateFavoredEnemy checks a cohort fixture's spent Favored Enemy uses.
func validateFavoredEnemy(class string, level int, f *SpellCohortFixture) error {
	if f.FavoredEnemySpent == 0 {
		return nil
	}
	if class != "ranger" || f.FavoredEnemySpent < 0 || f.FavoredEnemySpent > FavoredEnemyUses(level) {
		return fmt.Errorf("invalid Favored Enemy uses")
	}
	return nil
}

// projectFavoredEnemy lists the cohort Ranger's Favored Enemy row and use
// counter, and the free casting on its Hunter's Mark.
func projectFavoredEnemy(sheet *CharacterSheet, level int, f *SpellCohortFixture) {
	uses := FavoredEnemyUses(level)
	sheet.Resources = append(sheet.Resources, Resource{FeatureFavoredEnemy, "Favored Enemy: Hunter's Mark without a slot", uses - f.FavoredEnemySpent, uses, favoredEnemySource})
	sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureFavoredEnemy, "Favored Enemy (Hunter's Mark is always prepared; each use casts it at level 1 with no slot, and a Long Rest restores every use)", favoredEnemySource, false})
	if i := slices.IndexFunc(sheet.Spellcasting.Spells, func(s Spell) bool { return s.ID == HuntersMarkSpell }); i >= 0 {
		sheet.Spellcasting.Spells[i].Choices = append(slices.Clone(sheet.Spellcasting.Spells[i].Choices), SpellChoice{ID: CohortFavoredEnemy, Label: fmt.Sprintf("Favored Enemy: cast at level 1 without a slot (%d of %d uses remain)", uses-f.FavoredEnemySpent, uses)})
	}
}

// ---- Deft Explorer languages ----

// validateDeftLanguages checks a Ranger fixture's Deft Explorer languages:
// none, or two distinct languages from the creation tables at Ranger level 2.
func validateDeftLanguages(class string, level int, languages []string) error {
	if len(languages) == 0 {
		return nil
	}
	switch {
	case class != "ranger" || level < deftExplorerLevelMin:
		return fmt.Errorf("Deft Explorer's languages need Ranger level %d", deftExplorerLevelMin)
	case len(languages) != DeftExplorerLanguages || languages[0] == languages[1]:
		return fmt.Errorf("Deft Explorer gives two distinct languages")
	}
	for _, language := range languages {
		if !knownLanguage(language) || language == "Common" {
			return fmt.Errorf("choose languages from the standard or rare language table")
		}
	}
	return nil
}

// ChooseDeftExplorerLanguages records the two languages Deft Explorer gives a
// Ranger of level 2 or more (PDF p. 59), once, from the standard and rare
// language tables. Each must differ from the other and from every language the
// character already knows (known, which includes Common). It returns both
// grants with their own provenance and changes only b.
func ChooseDeftExplorerLanguages(b *Build, level int, languages, known []string) ([]LanguageProvenance, error) {
	if _, err := rangerFixture(b, level); err != nil {
		return nil, err
	}
	switch {
	case level < deftExplorerLevelMin:
		return nil, fmt.Errorf("Deft Explorer needs Ranger level %d", deftExplorerLevelMin)
	case len(b.Features.DeftLanguages) != 0:
		return nil, fmt.Errorf("Deft Explorer's languages were already chosen")
	}
	if err := validateDeftLanguages(b.Class, level, languages); err != nil {
		return nil, err
	}
	var out []LanguageProvenance
	for _, language := range languages {
		if slices.Contains(known, language) {
			return nil, fmt.Errorf("duplicate language %q", language)
		}
		out = append(out, LanguageProvenance{language, LanguageFromClass, languageTableSource})
	}
	b.Features.DeftLanguages = slices.Clone(languages)
	return out, nil
}

// ---- Relentless Hunter ----

// RelentlessHunterProtects reports damage that cannot break the Ranger's own
// live Hunter's Mark Concentration at campaign second now: the sheet has the
// feature and the Concentration is a Hunter's Mark. Another spell's
// Concentration, a Hex and an expired mark are unchanged, and Incapacitated,
// Unconscious, a new Concentration spell and expiry still end it.
func RelentlessHunterProtects(sheet *CharacterSheet, c *Concentration, now int) bool {
	return sheet != nil && c != nil && c.Spell == HuntersMarkSpell && c.StartedAt <= now && now < c.ExpiresAt && hasFeatureRow(sheet, FeatureRelentlessHunter)
}

// ---- Feral Senses ----

// projectFeralSenses lists Feral Senses' Blindsight on a Ranger sheet of
// class level.
func projectFeralSenses(sheet *CharacterSheet, level int) {
	if level < FeralSensesLevel {
		return
	}
	sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureFeralSenses, "Feral Senses (Blindsight 30 feet: you perceive a creature within range without sight, an Invisible one included unless Total Cover blocks it)", feralSensesSource, false})
	sheet.Senses = slices.DeleteFunc(sheet.Senses, func(s SheetSense) bool { return s.ID == BlindsightSense && s.Feet <= FeralSensesFeet })
	sheet.Senses = append(sheet.Senses, SheetSense{ID: BlindsightSense, Label: "Blindsight (Feral Senses)", Feet: FeralSensesFeet, Source: feralSensesSource})
}

// BlindsightFeet is the longest Blindsight range the sheet has, or 0.
func BlindsightFeet(sheet *CharacterSheet) int {
	feet := 0
	if sheet != nil {
		for _, s := range sheet.Senses {
			if s.ID == BlindsightSense {
				feet = max(feet, s.Feet)
			}
		}
	}
	return feet
}

// ---- Defensive Tactics ----

// DefensiveTacticsOptions are the Defensive Tactics options the level 7 Hunter
// picks one of.
func DefensiveTacticsOptions() []string {
	return []string{FeatureEscapeTheHorde, FeatureMultiattackDefense}
}

// validateDefensiveTactics checks a saved Defensive Tactics option: only a
// Hunter of Ranger level 7 or more has one, and it is one of the two options.
func validateDefensiveTactics(class string, level int, subclass, option string) error {
	if option == "" {
		return nil
	}
	if class != "ranger" || subclass != Hunter || level < DefensiveTacticsLevel || !slices.Contains(DefensiveTacticsOptions(), option) {
		return fmt.Errorf("%s is a chosen Hunter's choice of Escape the Horde or Multiattack Defense from Ranger level %d", defensiveTacticsLabel, DefensiveTacticsLevel)
	}
	return nil
}

// projectDefensiveTactics lists the one chosen Defensive Tactics option, and
// Superior Hunter's Defense's playable reaction row from Ranger level 15.
// Only the chosen option is a capability.
func projectDefensiveTactics(sheet *CharacterSheet, class string, level int, subclass, option string) {
	if class != "ranger" || subclass != Hunter {
		return
	}
	switch option {
	case FeatureEscapeTheHorde:
		sheet.Capabilities = append(sheet.Capabilities, Capability{option, "Escape the Horde (Defensive Tactics; Opportunity Attacks against you have Disadvantage)", escapeTheHordeSource, false})
	case FeatureMultiattackDefense:
		sheet.Capabilities = append(sheet.Capabilities, Capability{option, "Multiattack Defense (Defensive Tactics; a creature that hits you has Disadvantage on its other attack rolls against you this turn)", multiattackSource, false})
	}
}

// EscapeTheHordeApplies reports Disadvantage from Escape the Horde on an
// attack roll against the sheet's character: the Ranger chose the option and
// the attack is an Opportunity Attack. An ordinary attack is unaffected.
func EscapeTheHordeApplies(sheet *CharacterSheet, opportunity bool) bool {
	return opportunity && sheet != nil && hasFeatureRow(sheet, FeatureEscapeTheHorde)
}

// MultiattackDefenseApplies reports Disadvantage from Multiattack Defense on
// an attack roll by a creature that already hit the sheet's character this
// turn: the Ranger chose the option. Another creature's roll is unaffected.
func MultiattackDefenseApplies(sheet *CharacterSheet, creatureHitYouThisTurn bool) bool {
	return creatureHitYouThisTurn && sheet != nil && hasFeatureRow(sheet, FeatureMultiattackDefense)
}

// DefensiveTacticsSources are the source IDs of one applied Disadvantage.
func DefensiveTacticsSources(reason string) []string {
	switch reason {
	case EscapeTheHordeDisadvantage:
		return []string{escapeTheHordeSource}
	case MultiattackDefenseDisadvantage:
		return []string{multiattackSource}
	}
	return nil
}

// HasSuperiorDefense reports a Hunter of Ranger level 15 or more.
func HasSuperiorDefense(sheet *CharacterSheet) bool {
	return hasFeatureRow(sheet, FeatureSuperiorHuntersDefense)
}

// ---- Superior Hunter's Defense ----

// HuntersDefenseKind is the receipt kind of a use of Superior Hunter's
// Defense.
const HuntersDefenseKind = "ranger-hunters-defense"

// HuntersDefenseSource is Superior Hunter's Defense's source key.
const HuntersDefenseSource = superiorDefenseSource

// HuntersDefenseState is the Resistance a used Superior Hunter's Defense gives
// the player until the end of the turn it was used on: Round and Turn name
// that turn.
type HuntersDefenseState struct {
	DamageType string `json:"damage_type"`
	Round      int    `json:"round"`
	Turn       int    `json:"turn"`
}

// HuntersDefenseReason names why the Hunter can't answer a hit with Superior
// Hunter's Defense, or "". attack is the hit after its damage was applied and
// taken the damage it dealt. The trigger damage must benefit: a hit of one
// damage type the Hunter is not already Resistant to, that dealt damage. A
// hit with a second damage part is not answered.
func HuntersDefenseReason(sheet *CharacterSheet, attack *AttackReceipt, taken int) string {
	switch {
	case !HasSuperiorDefense(sheet):
		return fmt.Sprintf("Superior Hunter's Defense needs a Hunter of Ranger level %d or more.", SuperiorDefenseLevel)
	case attack == nil || attack.Outcome == "miss" || taken < 1 || !ValidDamageType(attack.DamageType):
		return "Superior Hunter's Defense answers damage you took."
	case len(attack.FoeExtra) != 0:
		return "Superior Hunter's Defense answers a hit of one damage type."
	case attack.Resistance != nil:
		return "You already have Resistance to that damage, so the Reaction would not help."
	}
	return ""
}

// HuntersDefenseReceipt is one use of Superior Hunter's Defense.
type HuntersDefenseReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Kind         string   `json:"kind"`
	DamageType   string   `json:"damage_type"`
	Taken        int      `json:"taken"`
	After        int      `json:"after"`
	Restored     int      `json:"restored"`
	Round        int      `json:"round"`
	SourceIDs    []string `json:"source_ids"`
}

// HuntersDefenseRestores is the Hit Points the halved hit gives back: those the
// hit took (hpLost), less what half the damage takes past the Temporary Hit
// Points (absorbed). A hit that something held at 1 Hit Point took fewer than
// its damage, so half of it can still take them all.
func HuntersDefenseRestores(taken, hpLost, absorbed int) int {
	return max(0, hpLost-max(0, taken/2-absorbed))
}

// ApplyHuntersDefense gives the Hunter Resistance to the hit's damage type
// until the end of the current turn (round, turn) and lowers the hit that
// triggered it: halved, rounded down. Temporary Hit Points it spent stay spent.
func ApplyHuntersDefense(sheet *CharacterSheet, attack *AttackReceipt, taken, hpLost, absorbed, round, turn int) (*HuntersDefenseState, *HuntersDefenseReceipt, error) {
	if reason := HuntersDefenseReason(sheet, attack, taken); reason != "" || round < 1 || turn < 0 || hpLost < 0 {
		return nil, nil, fmt.Errorf("Superior Hunter's Defense unavailable: %s", reason)
	}
	after := taken / 2
	restored := HuntersDefenseRestores(taken, hpLost, absorbed)
	return &HuntersDefenseState{DamageType: attack.DamageType, Round: round, Turn: turn}, &HuntersDefenseReceipt{RulesVersion: "srd-5.2.1", Kind: HuntersDefenseKind, DamageType: attack.DamageType, Taken: taken, After: after, Restored: restored, Round: round, SourceIDs: []string{superiorDefenseSource}}, nil
}

// HuntersDefenseResistance is the Resistance a live Superior Hunter's Defense
// gives: its damage type only, until the end of the turn.
func HuntersDefenseResistance(s *HuntersDefenseState) ResistanceSource {
	return ResistanceSource{ID: fmt.Sprintf("hunters-defense-%d-%d-%s", s.Round, s.Turn, s.DamageType), DamageType: s.DamageType, Name: "Superior Hunter’s Defense", Origin: "Superior Hunter’s Defense", Ends: "at the end of the current turn"}
}
