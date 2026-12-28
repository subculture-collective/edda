package engine

import (
	"context"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// rollWatch is how a creature on the player's side stands before a roll against it
// settles, so that a Wish for Roll Redo can take back what the roll did.
type rollWatch struct {
	id        uuid.UUID
	hp, maxHP int
	prone     bool
	had       []srd521.ConditionInstance
	shape     *combat.Shape
	// raw is the damage of an attack before anything lowers it.
	raw int
}

// watchRoll begins to watch the creature with this ID.
func watchRoll(e *combat.Encounter, id uuid.UUID) rollWatch {
	a := encounterActor(e, id)
	if a == nil {
		return rollWatch{}
	}
	return rollWatch{id: id, hp: a.HP, maxHP: a.MaxHP, prone: a.Prone, had: slices.Clone(a.Instances), shape: e.ShapeOf(id)}
}

// watchHit is watchRoll before the damage of an attack.
func watchHit(e *combat.Encounter, id uuid.UUID, attack *srd521.AttackReceipt) rollWatch {
	w := watchRoll(e, id)
	// A hit that knocks its target down does so before the damage.
	w.prone, w.raw = w.prone && attack.Condition != "prone-applied", attack.Damage
	for _, part := range attack.FoeExtra {
		w.raw += part.Damage
	}
	return w
}

// note adds what the roll did to the creature, and remembers it if that is anything.
func (w rollWatch) note(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, e *combat.Encounter, r combat.RecentRoll) error {
	a := encounterActor(e, w.id)
	// What a new shape takes with it can't be told apart from what the roll did.
	if a == nil || !a.Player && !a.Ally || e.ShapeOf(w.id) != w.shape {
		return nil
	}
	r.Of, r.Lost, r.Prone = w.id, max(0, w.hp-a.HP), a.Prone && !w.prone
	r.Felled = !a.Player && a.HP <= 0 && w.hp > 0
	for _, i := range a.Instances {
		if !slices.ContainsFunc(w.had, func(o srd521.ConditionInstance) bool { return o.ID == i.ID }) {
			r.Instances = append(r.Instances, i.ID)
		}
	}
	if a.Player && a.MaxHP < w.maxHP {
		_, _, stats, _, err := lockedCharacter(ctx, tx, campaign, a.ID)
		if err != nil {
			return err
		}
		lowered, err := srd521.DecodeHPMaxReductions(stats)
		if err != nil {
			return err
		}
		if len(lowered) > 0 {
			r.Lowered = lowered[len(lowered)-1].ID
		}
	}
	if r.Lost == 0 && len(r.Instances) == 0 && !r.Prone && r.Lowered == "" && r.Curse == "" {
		return nil
	}
	hit := e.NoteRoll(r)
	if r.Save != "" {
		return nil
	}
	// A save that the hit forced goes with the hit.
	for i := range e.Rolls {
		if o := &e.Rolls[i]; o.Save != "" && o.Of == w.id && slices.ContainsFunc(o.Instances, func(id string) bool { return slices.Contains(r.Instances, id) }) {
			o.Within = hit
		}
	}
	return nil
}

// noteHit remembers a foe's attack that hit. needs is the Armor Class that it had to
// reach.
func (w rollWatch) noteHit(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, e *combat.Encounter, by uuid.UUID, attack *srd521.AttackReceipt, needs int) error {
	if attack.Outcome == "miss" || attackRedirected(attack) {
		return nil
	}
	r := combat.RecentRoll{By: by, What: attack.Weapon, Die: attack.Die, Total: attack.Total, Needs: needs, Critical: attack.Outcome == "critical-hit"}
	a := encounterActor(e, w.id)
	if a == nil {
		return nil
	}
	if r.Critical {
		// The damage was mitigated as a whole, and so is the part without the extra dice.
		lost, dealt, spared := max(0, w.hp-a.HP), attack.Damage, 0
		if a.HP > 0 {
			// Temporary Hit Points took the rest.
			spared = max(0, dealt-lost)
		} else if !a.Player {
			// The receipt counts no more than the creature had left.
			dealt = w.raw
			if m := attack.Resistance; m != nil {
				dealt += m.After - m.Before
			}
		}
		r.Normal = lost
		if w.raw > 0 {
			r.Normal = min(lost, max(0, dealt*(w.raw-srd521.CriticalDice(attack))/w.raw-spared))
		}
	}
	if attack.Condition == srd521.RottingFistCursed {
		var err error
		if r.Curse, err = rottingCurse(ctx, tx, campaign, a); err != nil {
			return err
		}
	}
	return w.note(ctx, tx, campaign, e, r)
}

// rottingCurse is the ID of the curse that a Rotting Fist just put on a creature.
func rottingCurse(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, a *combat.EncounterActor) (string, error) {
	var curses []srd521.Curse
	var err error
	if a.Player {
		var stats []byte
		if _, _, stats, _, err = lockedCharacter(ctx, tx, campaign, a.ID); err == nil {
			curses, err = srd521.DecodeCurses(stats)
		}
	} else {
		curses, err = creatureCurses(ctx, tx, campaign, a.ID)
	}
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(curses, func(c srd521.Curse) bool { return c.Source == srd521.RottingFistSource })
	if i < 0 {
		return "", nil
	}
	return curses[i].ID, nil
}

// noteSave remembers a save that failed, and what it did.
func (w rollWatch) noteSave(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, e *combat.Encounter, by uuid.UUID, what, ability string, roll srd521.SaveRoll) error {
	if roll.Success || roll.Auto {
		return nil
	}
	return w.note(ctx, tx, campaign, e, combat.RecentRoll{By: by, What: what, Save: ability, Die: roll.Die, Total: roll.Total, Needs: roll.DC})
}

// armorAgainst is the player's Armor Class now against a foe's attack.
func armorAgainst(encounter *combat.Encounter, sheet *srd521.CharacterSheet, npc, player uuid.UUID) int {
	cover := combat.Space{Cover: encounter.CoverFrom(npc, player, encounter.Space.Cover)}
	return sheet.Defenses["armor-class"].Value + cover.CoverBonus() + encounter.ArmorBonus(player)
}

// armorNow is armorAgainst for a hit whose damage is about to come: a Reaction to the
// attack can have raised the Armor Class since the roll.
func armorNow(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, npc, player uuid.UUID, missile string) (int, error) {
	sheet, err := defendingSheet(ctx, tx, campaign, player)
	if err != nil {
		return 0, err
	}
	ac := armorAgainst(encounter, sheet, npc, player)
	if missile != "" {
		ac += sheet.RangedArmor().Value
	}
	return ac, nil
}
