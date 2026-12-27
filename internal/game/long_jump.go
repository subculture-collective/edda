package game

import (
	"fmt"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// LongJumpEntry is an ordinary Long Jump as far as the character gets; "long-12" is one of
// 12 feet.
const LongJumpEntry = "long"

// LongJump is a prepared Long Jump.
type LongJump struct {
	Feet    int
	Running bool
	// Landing is the Dexterity (Acrobatics) check that landing in Difficult Terrain takes.
	Landing *srd521.Check
}

// jumpFeet reads a jump's entry: a number of feet, and whether the entry names a Long Jump.
func jumpFeet(entry string) (feet int, long, ok bool) {
	if entry == LongJumpEntry {
		return 0, true, true
	}
	number, long := strings.CutPrefix(entry, LongJumpEntry+"-")
	feet, err := strconv.Atoi(number)
	return feet, long, err == nil && feet > 0 && strconv.Itoa(feet) == number
}

// prepareJump binds a jump to the encounter. A number of feet uses a live Jump spell or
// Boots of Striding and Springing; without either it is a Long Jump, as "long" always is.
func prepareJump(result *StoredAction, encounter *combat.Encounter, pc domain.PlayerCharacter, intent ActionIntent) error {
	p := result.Preview
	feet, long, ok := jumpFeet(intent.EntryID)
	if !ok {
		return fmt.Errorf("Choose a whole number of feet for Jump.")
	}
	effects, err := srd521.DecodeRangerEffects(pc.Stats)
	spell, boots := err == nil && srd521.JumpActive(effects, pc.ID.String(), result.Clock), srd521.SpringingBoots(pc.Stats, result.Clock)
	if long || !spell && !boots {
		return prepareLongJump(result, encounter, pc, feet)
	}
	encounter.PrepareJump(feet)
	p.Costs = []ActionCost{{ResourceID: "movement-feet", Amount: srd521.JumpMovementFeet}}
	p.Options = []string{fmt.Sprintf("Jump %d feet without changing range. Spend %d feet of movement, once this turn.", feet, srd521.JumpMovementFeet)}
	source := "srd-5.2.1:content/items/" + srd521.BootsOfStridingID
	if spell {
		source = "srd-5.2.1:content/spells/jump"
	}
	p.SourceIDs = append(p.SourceIDs, source)
	return nil
}

func prepareLongJump(result *StoredAction, encounter *combat.Encounter, pc domain.PlayerCharacter, feet int) error {
	p := result.Preview
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || sheet.Jumps == nil {
		return fmt.Errorf("Action previews are unavailable for this character build.")
	}
	running, doubled := encounter.RunningStart(), encounter.Budget.JumpDoubled
	farthest := sheet.Jumps.LongFeet(running, doubled)
	if feet == 0 {
		feet = min(farthest, encounter.Budget.Movement)
	}
	reach := fmt.Sprintf("Your Long Jump covers up to %d feet standing, or %d after you move 10 feet on foot right before it", sheet.Jumps.LongFeet(false, doubled), sheet.Jumps.LongFeet(true, doubled))
	if doubled {
		reach += "; Step of the Wind doubles both this turn"
	}
	if feet > farthest {
		return fmt.Errorf("%s.", reach)
	}
	if feet < 1 && encounter.Budget.Movement < 1 {
		return fmt.Errorf("You have no movement left to jump with.")
	}
	encounter.PrepareLongJump(feet)
	start := "standing"
	if running {
		start = "running"
	}
	p.Costs = []ActionCost{{ResourceID: "movement-feet", Amount: feet}}
	p.Options = []string{fmt.Sprintf("Long Jump (%s): %d feet for %d feet of movement, without changing range.", start, feet, feet), reach + "."}
	p.SourceIDs = append(p.SourceIDs, srd521.LongJumpSource)
	result.LongJump = &LongJump{Feet: feet, Running: running}
	result.farthestJump = min(farthest, encounter.Budget.Movement)
	if encounter.Difficult(pc.ID) {
		actor := encounter.Active()
		conditions := actor.Conditions.Clone()
		check := srd521.Check{Kind: srd521.AbilityCheck, Ability: "dexterity", Skill: "acrobatics", Conditions: &conditions, Roller: actor.ID.String(), Sees: encounter.Sees, Raging: encounter.RageOf(actor.ID) != nil}
		modifier, _, err := srd521.CheckModifier(sheet, check)
		if err != nil {
			return err
		}
		result.LongJump.Landing, p.Modifier = &check, &modifier
		p.Options = append(p.Options, fmt.Sprintf("You land in Difficult Terrain: a DC %d Dexterity (Acrobatics) check, or you fall Prone.", srd521.JumpLandingDC))
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/rules-glossary/prone")
	}
	return nil
}

// jumpChoices offers every distance of a Long Jump that the preview allows now.
func jumpChoices(prepared *StoredAction) {
	p := prepared.Preview
	if prepared.LongJump == nil || !p.Available || prepared.farthestJump < 1 || !strings.HasPrefix(p.Intent.EntryID, LongJumpEntry) {
		return
	}
	p.Choices = []srd521.CreationChoice{{Kind: p.Intent.Kind, EntryID: LongJumpEntry, Label: fmt.Sprintf("As far as you can: %d feet", prepared.farthestJump)}}
	for feet := 1; feet <= prepared.farthestJump; feet++ {
		p.Choices = append(p.Choices, srd521.CreationChoice{Kind: p.Intent.Kind, EntryID: fmt.Sprintf("%s-%d", LongJumpEntry, feet), Label: fmt.Sprintf("%d feet", feet)})
	}
}
