package game

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const ArcaneOrbSource = "srd-5.2.1:content/items/arcane-focus/variant/orb"

const WizardBookFocusSource = "srd-5.2.1:character/feature/wizard/spellcasting"

// HeldFocus is what stands in for a spell's Material component: the Spellcasting Focus in a
// caster's hand, or one it only carries.
type HeldFocus struct {
	ID     uuid.UUID
	Name   string
	Source string
	// Carried says that no hand holds it, so the spell still needs a free one.
	Carried bool
}

// option tells the player what the focus does for the cast.
func (h HeldFocus) option() string {
	switch {
	case srd521.IsComponentPouch(h.Source):
		return fmt.Sprintf("Your %s holds the unpriced Material component.", h.Name)
	case h.Carried:
		return fmt.Sprintf("Your %s is your Spellcasting Focus and replaces the unpriced Material component.", h.Name)
	}
	return fmt.Sprintf("The %s you hold is your Spellcasting Focus and replaces the unpriced Material component.", h.Name)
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

// materialOnHand reads what supplies the unpriced Material component of a spell: the focus in
// the caster's hand, a carried focus of a class that doesn't have to hold its own, or a
// Component Pouch. A focus serves only the spells of its class; the pouch serves every spell.
func materialOnHand(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, b *srd521.Build, spell srd521.CohortSpell, choice string, lock bool) (HeldFocus, error) {
	serves := focusServes(b, spell, choice)
	if serves {
		if focus, err := heldFocus(ctx, database, campaign, pc, b.Class, lock); err != nil || focus.ID != uuid.Nil {
			return focus, err
		}
	}
	all, err := gearAtHand(ctx, database, campaign, pc.ID, lock, func(id ItemIdentity) bool {
		return srd521.IsComponentPouch(id.Identity) || serves && srd521.CarriedFocus(b.Class, id.Identity)
	})
	if err != nil {
		return HeldFocus{}, err
	}
	if serves && srd521.EmblemOnShield(b.Class) {
		symbols, err := talismansOf(ctx, database, campaign, pc.ID, lock)
		if err != nil {
			return HeldFocus{}, err
		}
		all = append(symbols, all...)
	}
	if len(all) == 0 {
		return HeldFocus{}, nil
	}
	// A focus of the class goes before the pouch.
	slices.SortStableFunc(all, func(a, b GearItem) int {
		return cmp.Compare(btoi(srd521.IsComponentPouch(a.Identity)), btoi(srd521.IsComponentPouch(b.Identity)))
	})
	return HeldFocus{ID: all[0].ID, Name: all[0].Name, Source: all[0].Identity, Carried: true}, nil
}

// talismansOf reads the magic items that serve this character as a Holy Symbol.
func talismansOf(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, lock bool) ([]GearItem, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,name,properties->>'srd521_item' FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND `+attunedTalisman("$3")+` ORDER BY id`+locking, campaign, actor, srd521.HolyTalismans)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (GearItem, error) {
		var g GearItem
		return g, row.Scan(&g.ID, &g.Name, &g.Identity)
	})
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// materialReplaced reports a spell whose Material component a focus or a Component Pouch can
// replace: one with no price that isn't consumed.
func materialReplaced(b *srd521.Build, spell srd521.CohortSpell, choice string) bool {
	if b.Casting == nil || b.Features == nil || !spell.NeedsComponents(choice) {
		return false
	}
	need := spell.ComponentNeed()
	return need.Material != "" && !need.Costly && !need.Consumed
}

// focusServes reports a spell that the class can cast through its Spellcasting Focus.
func focusServes(b *srd521.Build, spell srd521.CohortSpell, choice string) bool {
	return !isInitiateFree(choice) && srd521.FocusServes(b, spell.ID)
}

// ownsGear reports a character whose starting equipment Edda handed out. Such a caster needs
// the focus itself; the records of older characters count one as always there.
func ownsGear(stats []byte) bool {
	var record struct {
		Creation struct {
			Class   string `json:"pending_class"`
			Package string `json:"equipment_package"`
		} `json:"srd521_creation"`
	}
	return json.Unmarshal(stats, &record) == nil && (record.Creation.Class != "" || record.Creation.Package != "")
}

// materialReason says how to supply a spell's unpriced Material component.
func materialReason(b *srd521.Build, spell srd521.CohortSpell, choice string) string {
	if !focusServes(b, spell, choice) {
		return "This spell needs its Material component: carry a Component Pouch first."
	}
	how := ""
	switch b.Class {
	case "bard":
		how = "carry a Musical Instrument or a Component Pouch"
	case "cleric", "paladin":
		how = "carry a Holy Symbol or a Component Pouch"
	case "druid":
		how = "hold your Druidic Focus or carry a Component Pouch"
	case "ranger":
		how = "carry a Druidic Focus or a Component Pouch"
	case "sorcerer":
		how = "carry an Arcane Focus or a Component Pouch"
	case "warlock":
		how = "hold your Arcane Focus or carry a Component Pouch"
	case "wizard":
		how = "hold your Arcane Focus or your spellbook, or carry a Component Pouch"
	default:
		return "This spell needs its Material component: carry a Component Pouch first."
	}
	return "This spell needs its Material component or a Spellcasting Focus: " + how + " first."
}
