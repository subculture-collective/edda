package game

import (
	"context"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const ArcaneOrbSource = "srd-5.2.1:content/items/arcane-focus/variant/orb"

const WizardBookFocusSource = "srd-5.2.1:character/feature/wizard/spellcasting"

// HeldFocus is the Spellcasting Focus in a caster's hand.
type HeldFocus struct {
	ID     uuid.UUID
	Name   string
	Source string
}

// heldFocus reads the focus of the class's kind that the character holds: one
// ordinary item in a hand, or a magic wand. Its own hand supplies the Material and Somatic
// components, so what else is held must leave room for it. A spellbook serves
// only the Wizard it belongs to. ID is uuid.Nil when there is none.
func heldFocus(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, class string, lock bool) (HeldFocus, error) {
	held, err := ReadHeldObjects(ctx, database, campaign, pc.ID, lock)
	if err != nil {
		return HeldFocus{}, err
	}
	rows, err := database.Query(ctx, `SELECT id,properties,rarity='common' FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND equipped AND quantity=1 ORDER BY id`, campaign, pc.ID)
	if err != nil {
		return HeldFocus{}, err
	}
	type record struct {
		ID         uuid.UUID
		Properties []byte
		Common     bool
	}
	records, err := pgx.CollectRows(rows, pgx.RowToStructByPos[record])
	if err != nil {
		return HeldFocus{}, err
	}
	for _, r := range records {
		item, ok := srd521.ReadHandItem(r.Properties)
		if !ok || !srd521.CastsThrough(class, item.Focus) || item.Focus == srd521.FocusBook && item.Owner != pc.ID.String() {
			continue
		}
		if _, magic := srd521.ReadMagicItem(r.Properties); !magic && !r.Common {
			continue
		}
		grapples, err := grapplingHands(ctx, database, campaign, pc.ID)
		if err != nil {
			return HeldFocus{}, err
		}
		others := held
		others.Drop = slices.DeleteFunc(slices.Clone(held.Drop), func(h HeldItem) bool { return h.ID == r.ID })
		if handsReason(others, len(grapples)) == "" {
			return HeldFocus{ID: r.ID, Name: item.Name, Source: item.SourceID}, nil
		}
	}
	return HeldFocus{}, nil
}

// focusCanSupply reports a spell of the class whose Material
// component a held focus replaces: one with no price that isn't consumed.
func focusCanSupply(b *srd521.Build, spell srd521.CohortSpell, choice string) bool {
	if b.Casting == nil || b.Features == nil || len(srd521.ClassFoci(b.Class)) == 0 || !spell.NeedsComponents(choice) {
		return false
	}
	need := spell.ComponentNeed()
	if need.Material == "" || need.Costly || need.Consumed {
		return false
	}
	if isInitiateFree(choice) {
		return false
	}
	return srd521.FocusServes(b, spell.ID)
}

// focusReason says how to supply a spell's Material component when the class
// casts through a focus it isn't holding.
func focusReason(class string) string {
	switch class {
	case "druid", "ranger":
		return "This spell needs its Material component or a Spellcasting Focus: hold your Druidic Focus first."
	case "sorcerer", "warlock":
		return "This spell needs its Material component or a Spellcasting Focus: hold your Arcane Focus first."
	case "wizard":
		return "This spell needs its Material component or a Spellcasting Focus: hold your Arcane Focus or your spellbook first."
	}
	return ""
}
