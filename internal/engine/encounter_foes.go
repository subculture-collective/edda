package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// aimsMove reports a move that may name the foe it goes toward or away from.
func aimsMove(kind string) bool {
	return kind == combat.EncounterApproach || kind == combat.EncounterRetreat
}

// encounterFoe is a prepared target joining a new encounter, with its stat
// block's initiative modifier and Speed.
func encounterFoe(t game.MartialTarget) (combat.FoeStart, error) {
	foe := combat.EncounterActor{ID: t.ID, Name: t.Name, HP: t.HP, MaxHP: t.HP}
	if t.Horse != nil {
		m, err := t.Horse.Record()
		if err != nil {
			return combat.FoeStart{}, err
		}
		foe.Size, foe.Speed, foe.MaxHP, foe.Initiative = t.Horse.Form.Size, t.Horse.Form.Speed, m.HP.Average, m.Initiative.Modifier
	}
	if t.Bandit != nil {
		m, _, err := t.Bandit.Record()
		if err != nil {
			return combat.FoeStart{}, err
		}
		foe.Initiative = m.Initiative.Modifier
		foe.Speed = m.Speeds["walk"]
	}
	if t.Beast != nil {
		m, err := t.Beast.Pinned()
		if err != nil {
			return combat.FoeStart{}, err
		}
		foe.Initiative = m.Initiative.Modifier
		foe.Speed = m.Speeds["walk"]
	}
	if t.Foe != nil {
		foe.Size = t.Foe.Size
		m, err := t.Foe.Record()
		if err != nil {
			return combat.FoeStart{}, err
		}
		if t.Foe.Slug == srd521.FoeImp || t.Foe.Slug == srd521.FoeQuasit || t.Foe.Slug == srd521.FoeSprite || t.Foe.Slug == srd521.FoePseudodragon {
			foe.Size = m.Sizes[0]
		}
		foe.Initiative = m.Initiative.Modifier
		foe.Speed = m.Speeds["walk"]
		if walk, _, ok := srd521.ShiftFormSpeed(t.Foe.Slug, t.Foe.Form); ok {
			foe.Speed = walk
		}
		if t.Foe.Slug == srd521.FoeVenomousSnake {
			foe.Size = m.Sizes[0]
		}
		if t.Foe.Body() != nil {
			foe.Size, foe.Speed = srd521.LargestSize(m.Sizes), m.Pace()
		}
		// A roster foe that joins wounded keeps its stat block's Hit Point
		// maximum, so healing can restore it.
		foe.MaxHP = max(t.HP, m.HP.Average)
		foe.SpentUses = slices.Clone(t.SpentUses)
	}
	var summon *srd521.Summon
	if t.Summon != nil {
		m, err := t.Summon.Record()
		if err != nil {
			return combat.FoeStart{}, err
		}
		foe.Initiative = m.Initiative.Modifier
		foe.Speed = max(m.Speeds["walk"], m.Speeds["fly"])
		// A familiar moves with the Speed of the form that its Shape-Shift gave it.
		if t.Summon.Familiar() && t.Foe != nil {
			if foe.Speed, err = t.Summon.FormPace(t.Foe.Form); err != nil {
				return combat.FoeStart{}, err
			}
		}
		if t.Summon.Phantom() {
			foe.Size, foe.MaxHP = m.Sizes[0], t.Summon.MaxHP
		}
		bond := *t.Summon
		summon = &bond
	}
	space := t.Space
	start := combat.FoeStart{Actor: foe, Facts: combat.FoeFacts{Horse: t.Horse, Space: &space, Bandit: t.Bandit, Beast: t.Beast, Foe: t.Foe, Tactic: t.Tactic, Summon: summon}, Incapacitated: t.KnockOut.Live()}
	if t.Shape != nil {
		start.StartShape(*t.Shape)
	}
	return start, nil
}

// turnOrderNote lists the encounter's turn order with each initiative total.
func turnOrderNote(encounter *combat.Encounter) string {
	order := make([]string, len(encounter.Actors))
	for i, a := range encounter.Actors {
		order[i] = fmt.Sprintf("%s (%d)", a.Name, a.Initiative)
	}
	return " Turn order: " + strings.Join(order, ", ") + "."
}

// resolveEncounterNPCs runs each NPC turn that follows the player's action,
// in initiative order, until the player's turn comes, a Reaction waits or the
// encounter ends. Each NPC is the focus during its own turn. It returns the
// attack and effect receipts, for each effect the number (from 1) of the
// attack that caused it, the turns' narrative and how far each NPC closed in.
func resolveEncounterNPCs(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice, emanation *emanationRun, resume *npcResume) ([]*srd521.AttackReceipt, []*srd521.EffectReceipt, []int, string, string, error) {
	receipts, effects, after := []*srd521.AttackReceipt{}, []*srd521.EffectReceipt{}, []int{}
	narrative, moved := "", ""
	// No turn starts while Alert's Initiative Swap waits, or once the encounter is
	// over: an action after a fight still reads the encounter that ended.
	if encounter.AlertSwap || encounter.Status != "active" {
		return receipts, effects, after, narrative, moved, nil
	}
	multi := encounter.Multi()
	for first := true; first || (encounter.Status == "active" && !encounter.Active().Player && encounter.Reaction.Pending == nil); first = false {
		active := encounter.Active().ID
		if ally := encounter.Active(); ally.Ally && resume == nil && encounter.Status == "active" && encounter.Reaction.Pending == nil {
			name := ally.Name
			turn, way, note, err := resolveAllyTurn(ctx, tx, campaignID, encounter, dice, emanation)
			if err != nil {
				return nil, nil, nil, "", "", err
			}
			narrative += way
			if len(turn) > 0 {
				narrative += " " + name + " attacks " + turn[0].Target + ":" + npcTurnNarrative(turn, nil, nil)
			}
			narrative += note
			receipts = append(receipts, turn...)
			if encounter.Active().ID == active {
				break
			}
			continue
		}
		if !encounter.Active().Player && resume == nil {
			if err := encounter.FocusOn(active); err != nil {
				return nil, nil, nil, "", "", ErrActionRefresh
			}
		}
		foe := encounter.FocusFoe()
		id, name := foe.ID, foe.Name
		before := -1
		if encounter.Beast != nil || encounter.Bandit != nil || encounter.Foe != nil {
			before = encounter.DistanceTo(id)
		}
		if emanation != nil {
			emanation.blown = 0
		}
		turnAfter := []int{}
		spells := len(encounter.FoeSpells())
		turn, turnEffects, err := resolveEncounterNPC(ctx, tx, campaignID, encounter, dice, &turnAfter, emanation, resume)
		if err != nil {
			return nil, nil, nil, "", "", err
		}
		resume = nil
		// A spell the foe cast as its turn started comes first.
		for _, spell := range encounter.FoeSpells()[spells:] {
			narrative += spell.Note()
		}
		if multi && len(turn) > 0 {
			if attacksAlly(encounter, turn[0]) {
				narrative += " " + name + " attacks " + turn[0].Target + ":"
			} else {
				narrative += " " + name + ":"
			}
		}
		narrative += npcTurnNarrative(turn, turnEffects, turnAfter)
		for _, n := range turnAfter {
			after = append(after, n+len(receipts))
		}
		receipts, effects = append(receipts, turn...), append(effects, turnEffects...)
		d := encounter.DistanceTo(id)
		if emanation != nil && d >= 0 {
			// It walked before the wind pushed it at the end of its turn.
			d -= emanation.blown
		}
		if d >= 0 && before > d {
			moved += fmt.Sprintf(" %s moved %d feet closer; target distance is now %d feet.", name, before-d, d)
		}
		if encounter.Active().ID == active {
			break
		}
	}
	return receipts, effects, after, narrative, moved, nil
}

// attacksAlly reports an attack aimed at one of the player's allies.
func attacksAlly(encounter *combat.Encounter, attack *srd521.AttackReceipt) bool {
	for _, a := range encounter.Actors {
		if a.Ally && a.ID.String() == attack.TargetID {
			return true
		}
	}
	return false
}

func (e *Engine) PreviewMount(ctx context.Context, campaign uuid.UUID, choice string) (*game.ActionPreview, error) {
	prepared, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: combat.EncounterMount, EntryID: choice})
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}
