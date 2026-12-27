package game

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

func init() {
	cohortRules[srd521.ArcaneHandSpell] = "A Large hand of force appears within 120 feet, with AC 20 and as many Hit Points as your maximum, for up to 1 minute of Concentration. It moves up to 60 feet to a creature you can see and does one thing: Clenched Fist strikes with a melee spell attack for 5d8 Force damage; Forceful Hand pushes a Huge or smaller creature that fails a Strength save; Grasping Hand grapples a Huge or smaller creature that fails a Dexterity save, and a Bonus Action then crushes it for 4d6 Bludgeoning damage plus your spellcasting ability modifier; Interposing Hand gives you Half Cover against that creature and is Difficult Terrain for it. On your later turns a Bonus Action moves the hand and does one of these again. A higher slot adds 2d8 to the fist and 2d6 to the crush for each level above 5. Edda plays the hand only in a fight."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.ArcaneHandSpell)
}

// HandRecord is what the lasting spell keeps of an Arcane Hand.
type HandRecord struct {
	HP    int `json:"hp"`
	MaxHP int `json:"max_hp"`
}

// StrikeHand takes damage from the hand, and reports that it has no Hit Points left.
func (m *StoryMagic) StrikeHand(damage int, kind string) (takes int, breaks bool) {
	hand := *m.Hand
	takes = min(srd521.HandTakes(damage, kind), hand.HP)
	hand.HP -= takes
	m.Hand = &hand
	return takes, hand.HP == 0
}

func (m StoryMagic) handNotes() []string {
	if m.Hand == nil {
		return nil
	}
	return []string{fmt.Sprintf("%d of %d Hit Points", m.Hand.HP, m.Hand.MaxHP)}
}

func (m StoryMagic) handLine() string {
	if m.Hand == nil {
		return ""
	}
	return fmt.Sprintf(" The hand has %d of %d Hit Points. When something damages it outside a fight, call %s.", m.Hand.HP, m.Hand.MaxHP, domain.HarmWallTool)
}

// LiveHand is the character's Arcane Hand where the character is, or nil.
func LiveHand(stats []byte, location *uuid.UUID, now int) *StoryMagic {
	if location == nil {
		return nil
	}
	for _, m := range StoryMagicOn(stats, location, now) {
		if m.Hand != nil && m.Location == *location {
			return &m
		}
	}
	return nil
}

// SaveHand stores the Hit Points that a character's hand has now.
func SaveHand(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, hand StoryMagic) error {
	h, _, _, err := ReadCasterMagic(ctx, database, campaign, caster)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(h.Magic, func(m StoryMagic) bool { return m.Cast == hand.Cast })
	if i < 0 {
		return nil
	}
	h.Magic[i].Hand = hand.Hand
	return SaveHeldMagic(ctx, database, campaign, h)
}

// HandPlan is what a prepared use of Arcane Hand reads.
type HandPlan struct {
	Does  string
	Later bool
	// Cast is the spell of a later use, and Modifier the caster's spellcasting ability
	// modifier.
	Cast     uuid.UUID
	HP       int
	Modifier int
	options  []string
}

// prepareArcaneHand offers the creatures the hand can do something to.
func prepareArcaneHand(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, plan *CohortPlan, slot, now int, lock bool) (string, error) {
	does, later, ok := srd521.HandChoice(plan.Choice)
	if !ok {
		return "Choose what the hand does.", nil
	}
	if sheet == nil || sheet.Spellcasting == nil {
		return "You cast no spells.", nil
	}
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	if enc == nil || enc.Status != "active" {
		return "Edda plays Arcane Hand only in a fight.", nil
	}
	if enc.Active().ID != pc.ID {
		return "You command the hand on your turn.", nil
	}
	dc := srd521.SpellSaveDC(sheet)
	hand := &HandPlan{Does: does, Later: later, HP: pc.MaxHP, Modifier: sheet.Spellcasting.Modifier.Value}
	plan.ArcaneHand, plan.MaxTargets = hand, 1
	if later {
		live := LiveHand(pc.Stats, pc.CurrentLocationID, now)
		if live == nil {
			return "You have no hand here.", nil
		}
		hand.Cast, hand.HP, plan.RepeatSlot, slot = live.Cast, live.Hand.HP, live.Slot, live.Slot
		enc.SetHand(live.Cast)
		if does != srd521.HandCrush && enc.Hand.Round >= enc.Round {
			return "You can move the hand again on your next turn.", nil
		}
		hand.options = append(hand.options, fmt.Sprintf("The hand has %d of %d Hit Points left.", live.Hand.HP, live.Hand.MaxHP))
	} else {
		hand.options = append(hand.options, fmt.Sprintf("The hand has AC %d and %d Hit Points. The spell ends when it has none left.", srd521.ArcaneHandAC, pc.MaxHP))
	}
	switch does {
	case srd521.HandFist:
		hand.options = append(hand.options, fmt.Sprintf("Melee spell attack from beside the creature. On a hit it takes %dd8 Force damage.", srd521.HandFistDice(slot)))
	case srd521.HandForce:
		hand.options = append(hand.options, fmt.Sprintf("Strength save, DC %d. On a failure the hand pushes the creature up to %d feet away from you and goes with it.", dc, srd521.HandPushFeet(hand.Modifier)))
	case srd521.HandGrasp:
		hand.options = append(hand.options, fmt.Sprintf("Dexterity save, DC %d. On a failure the hand grapples the creature, which can use its action to try to escape.", dc))
	case srd521.HandInterpose:
		hand.options = append(hand.options, "You have Half Cover against what this creature does from beyond the hand, and the hand's space is Difficult Terrain for it.")
	case srd521.HandCrush:
		hand.options = append(hand.options, fmt.Sprintf("%dd6%+d Bludgeoning damage, with no saving throw.", srd521.HandCrushDice(slot), hand.Modifier))
	}
	if held := enc.HandHolds(); later && held != uuid.Nil && does != srd521.HandCrush {
		hand.options = append(hand.options, "The hand lets go of the creature it holds.")
	}
	plan.Targets, err = readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{anywhere: true}, lock)
	if err != nil {
		return "", err
	}
	if does == srd521.HandCrush {
		held := enc.HandHolds()
		plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool { return t.ID != held })
		if len(plan.Targets) == 0 {
			return "The hand holds nobody.", nil
		}
		return "", nil
	}
	plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool { return !handGoesTo(enc, t.ID, does, !later) })
	if plan.Targets, err = withDefense(ctx, database, campaign.ID, plan.Targets, lock); err != nil {
		return "", err
	}
	if len(plan.Targets) == 0 {
		return "The hand can get to no creature you can see.", nil
	}
	return handFits(ctx, database, campaign.ID, pc, plan, lock)
}

// handGoesTo reports a foe that the player can see and that nothing keeps the hand
// from.
func handGoesTo(enc *combat.Encounter, id uuid.UUID, does string, cast bool) bool {
	space := enc.SpaceOf(id)
	return enc.IsFoe(id) && enc.Living(id) && space != nil && space.Validate() == nil && space.Cover != "total" && space.Behind == nil &&
		enc.PlayerSees(id) && enc.HandReaches(id, does, cast)
}

// handFits leaves the creatures that are not too big for the hand to push or grapple.
// The hand does its work from beside them, so the player's own distance and cover don't
// count.
func handFits(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, plan *CohortPlan, lock bool) (string, error) {
	reason := ""
	fits := []CohortTarget{}
	for _, t := range plan.Targets {
		if does := plan.ArcaneHand.Does; does == srd521.HandForce || does == srd521.HandGrasp {
			facts, err := ReadCreatureFacts(ctx, database, campaign, t.ID, pc.ID, pc.CurrentLocationID, lock)
			if err != nil {
				return "", err
			}
			if facts == nil || facts.Defense == nil || does == srd521.HandForce && facts.Defense.Strength == nil {
				reason = "Edda doesn't know the saving throw of " + t.Name + "."
				continue
			}
			size, err := creatureSizeNow(ctx, database, campaign, t.ID, facts.Properties)
			if err != nil {
				reason = "Edda doesn't know the size of " + t.Name + "."
				continue
			}
			if srd521.HandTooBig(does, size) {
				reason = t.Name + " is Gargantuan, too big for the hand."
				continue
			}
		}
		t.Distance, t.Cover, t.SwordOrigin = srd521.ArcaneHandReachFeet, "none", true
		fits = append(fits, t)
	}
	plan.Targets = fits
	if len(fits) > 0 {
		return "", nil
	}
	return reason, nil
}

// escapeChecks are a creature's Strength (Athletics) and Dexterity (Acrobatics) checks.
// known is false when nothing says how strong it is.
func escapeChecks(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, facts *CreatureFacts) (athletics, acrobatics CreatureCheck, known bool, err error) {
	block, trained, err := ownBlock(ctx, database, campaign, facts.ID)
	switch {
	case err != nil:
		return athletics, acrobatics, false, err
	case block != nil:
		athletics, _ = blockCheck(*block, trained, "athletics", "str")
		acrobatics, _ = blockCheck(*block, trained, "acrobatics", "dex")
		return athletics, acrobatics, true, nil
	case facts.Defense != nil && facts.Defense.Strength != nil:
		return CreatureCheck{Modifier: *facts.Defense.Strength}, CreatureCheck{Modifier: facts.Dex}, true, nil
	}
	return athletics, CreatureCheck{Modifier: facts.Dex}, false, nil
}

// ownBlock is the stat block of a creature, or nil when it has none, and the skill of a
// Commoner's Training.
func ownBlock(ctx context.Context, database statedb.DBTX, campaign, id uuid.UUID) (*srd521.Monster, string, error) {
	var target []byte
	var training string
	if err := database.QueryRow(ctx, `SELECT properties->'srd521_target',COALESCE(properties->>'`+srd521.TrainingKey+`','') FROM npcs WHERE id=$1 AND campaign_id=$2`, id, campaign).Scan(&target, &training); err != nil {
		return nil, "", fmt.Errorf("read the creature: %w", err)
	}
	block, err := creatureBlock(ctx, database, campaign, id, target)
	if err != nil || block == nil {
		return nil, "", err
	}
	trained, ok, err := srd521.CommonerTraining{Skill: training}.Trained(*block)
	if err != nil || !ok {
		return block, "", err
	}
	return &trained, training, nil
}

// AthleticsCheck is a creature's Strength (Athletics) check, when a stat block or the
// owner's rulings say how strong it is.
func AthleticsCheck(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, facts *CreatureFacts) (check CreatureCheck, known bool, err error) {
	check, _, known, err = escapeChecks(ctx, database, campaign, facts)
	return check, known, err
}

// EscapeCheck is a creature's better check for the action that escapes a grapple, and
// what it is called: Strength (Athletics) or Dexterity (Acrobatics). A creature without
// a stat block uses the saving throws that the owner ruled for it.
func EscapeCheck(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, facts *CreatureFacts) (check CreatureCheck, ability, name string, err error) {
	athletics, acrobatics, known, err := escapeChecks(ctx, database, campaign, facts)
	if err != nil {
		return check, "", "", err
	}
	if !known || acrobatics.Modifier > athletics.Modifier {
		return acrobatics, "dexterity", "Dexterity (Acrobatics)", nil
	}
	return athletics, "strength", "Strength (Athletics)", nil
}
