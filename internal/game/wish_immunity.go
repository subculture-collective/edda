package game

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const (
	// wishImmunityKey holds what the next Wish for Spell Immunity is against, on its caster.
	wishImmunityKey     = "srd521_wish_immunity"
	wishImmunityProfile = "wish-immunity-v1"
	// anotherEffect is the answer for an effect that isn't one of srd521.ImmunitySpells.
	anotherEffect = "other"
)

// readWishImmunity is what the player named for the next Wish, or nil.
func readWishImmunity(stats []byte, location *uuid.UUID) *srd521.WishedImmunity {
	var fact struct {
		Profile  string    `json:"profile"`
		Location uuid.UUID `json:"location_id"`
		srd521.WishedImmunity
	}
	if location == nil || !readContact(stats, wishImmunityKey, &fact) || fact.Profile != wishImmunityProfile || fact.Location != *location || !fact.Valid() {
		return nil
	}
	return &fact.WishedImmunity
}

// wishImmunity asks which spell or other effect a Wish makes creatures immune to. The
// player alone decides it.
func (b *sceneBuilder) wishImmunity() *SceneForm {
	spell := SceneField{ID: "spell", Player: true, Label: "The spell", Kind: SceneOne}
	for _, s := range srd521.ImmunitySpells() {
		spell.Options = append(spell.Options, SceneOption{ID: s.ID, Label: s.Label})
	}
	spell.Options = append(spell.Options, SceneOption{ID: anotherEffect, Label: "Another spell or magical effect", Detail: "the storyteller plays the immunity, and the rules don't apply it"})
	effect := SceneField{ID: "effect", Player: true, When: &SceneWhen{Field: "spell", Option: anotherEffect}, Label: "What the creatures are immune to", Kind: SceneText, Max: 80}
	if now := readWishImmunity(b.pc.Stats, b.pc.CurrentLocationID); now != nil {
		if spell.Value = []string{now.Spell}; now.Spell == "" {
			spell.Value, effect.Value = []string{anotherEffect}, []string{now.Effect}
		}
	}
	form := &SceneForm{Title: "What the creatures become immune to", Fields: []SceneField{spell, effect},
		Help: "One spell, or one other magical effect. The immunity lasts 8 hours."}
	return b.settle(form, wishImmunityKey, "", func(stats []byte) bool { return readWishImmunity(stats, b.pc.CurrentLocationID) == nil }, func(v SceneAnswers) (any, error) {
		if id := v.one("spell"); id != anotherEffect {
			return b.fact(wishImmunityProfile, map[string]any{"spell": id}), nil
		}
		return b.fact(wishImmunityProfile, map[string]any{"effect": v.one("effect")}), nil
	})
}

// immunityRules says what a Wish for Spell Immunity does.
func immunityRules(w *srd521.WishedImmunity) string {
	const who = "Up to 10 creatures that you see are immune to "
	switch {
	case w == nil:
		return who + "one spell or other magical effect for 8 hours."
	case w.Spell == "":
		return who + w.Text() + " for 8 hours. The storyteller plays that: the rules don't apply it by themselves."
	}
	return who + w.Text() + " for 8 hours, whoever casts it. The conditions, damage and saving throws of a casting that is already on one of them stop meanwhile, too."
}

// SpellShut says which of these creatures are immune to a spell at campaign second now.
func SpellShut(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, spell string, now int, creatures ...uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	all, err := immuneCreatures(ctx, database, campaign, now)
	if err != nil {
		return nil, err
	}
	for _, c := range all {
		for _, id := range creatures {
			if c.ID == id && srd521.ShutWards(c.Immunities).Shuts(spell) {
				out[id] = true
			}
		}
	}
	return out, nil
}

// immuneCreature is a creature with a live Spell Immunity.
type immuneCreature struct {
	ID         uuid.UUID
	Name       string
	Immunities []srd521.SpellImmunity
}

// immuneCreatures are the creatures and characters of the campaign that a Wish makes immune
// to something at campaign second now.
func immuneCreatures(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, now int) ([]immuneCreature, error) {
	const key = `'` + srd521.SpellImmunitiesKey + `'`
	rows, err := database.Query(ctx, `SELECT id,name,jsonb_build_object(`+key+`,stats->`+key+`) FROM player_characters WHERE campaign_id=$1 AND stats ? `+key+`
 UNION ALL SELECT id,name,jsonb_build_object(`+key+`,properties->`+key+`) FROM npcs WHERE campaign_id=$1 AND properties ? `+key+` ORDER BY 2,1`, campaign)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []immuneCreature
	for rows.Next() {
		var c immuneCreature
		var raw []byte
		if err := rows.Scan(&c.ID, &c.Name, &raw); err != nil {
			return nil, err
		}
		if c.Immunities, err = srd521.DecodeSpellImmunities(raw, now); err != nil {
			return nil, err
		}
		if len(c.Immunities) > 0 {
			out = append(out, c)
		}
	}
	return out, rows.Err()
}

// immunityLines tell the storyteller what a character is immune to by a Wish, and what the
// character's own Wish makes others immune to.
func immunityLines(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int) ([]string, error) {
	all, err := immuneCreatures(ctx, database, campaign, now)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, c := range all {
		for _, i := range c.Immunities {
			rest := " (Wish), for " + srd521.TimeLeft(i.ExpiresAt-now) + " more"
			if c.ID == actor {
				out = append(out, "is immune to "+i.Text()+rest+": nothing of it affects them")
			} else if i.CasterID == actor.String() {
				out = append(out, "has made "+c.Name+" immune to "+i.Text()+rest+": nothing of it affects that creature")
			}
		}
	}
	return out, nil
}

// markSpellShut puts the immunities of the foes on their wards. The wards of the player and
// their allies are read with the others.
func markSpellShut(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, now int, encounter *combat.Encounter) error {
	all, err := immuneCreatures(ctx, database, campaign, now)
	if err != nil {
		return err
	}
	for i := range encounter.Actors {
		a := &encounter.Actors[i]
		if a.Player || a.Ally {
			continue
		}
		a.Wards = srd521.Wards{}
		for _, c := range all {
			if c.ID == a.ID {
				a.Wards = srd521.ShutWards(c.Immunities)
			}
		}
	}
	return nil
}

// prepareImmunity reads what the player named for a Wish for Spell Immunity, or says that
// they have to.
func prepareImmunity(pc domain.PlayerCharacter, plan *CohortPlan) string {
	if plan.Immunity = readWishImmunity(pc.Stats, pc.CurrentLocationID); plan.Immunity == nil {
		return "Say first which spell or other magical effect the creatures become immune to."
	}
	return ""
}
