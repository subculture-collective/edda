package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// preparePactBlade previews the owning Warlock's Pact of the Blade: conjure
// the weapon the entry names and bond with it, bond with the magic weapon that it
// names, or "end" to dismiss the bond. Each is a Bonus Action, which an
// encounter's turn spends. It rolls and writes nothing.
func preparePactBlade(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "charisma"})
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: p}
	p.Intent = intent
	if !p.Available {
		return result, nil
	}
	p.Available, p.Modifier, p.Targets = false, nil, []ActionTarget{}
	p.Reason = "Pact of the Blade needs a Warlock with that invocation."
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &envelope) != nil || pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || envelope.Build == nil {
		return result, nil
	}
	// A bond the away ruling ended is already gone: nothing is left to dismiss.
	bondID, lapsed, err := readPactBond(ctx, database, campaign.ID, pc.ID)
	if err != nil {
		return nil, err
	}
	if lapsed {
		envelope.Build.Features.PactWeapon, envelope.Build.Features.PactMagic = "", false
	}
	if reason := srd521.PactBladeReason(envelope.Build, intent.EntryID); reason != "" {
		p.Reason = reason
		return result, nil
	}
	old, kept := envelope.Build.Features.PactWeapon, envelope.Build.Features.PactMagic
	if old == "" {
		bondID = uuid.Nil
	}
	touched, magic := srd521.PactTouched(intent.EntryID)
	var item *PactItem
	if magic {
		if item, err = ReadPactItem(ctx, database, campaign.ID, pc.ID, touched, lock); err != nil {
			return nil, err
		}
		switch {
		case item == nil:
			p.Reason = "You carry no such magic weapon."
			return result, nil
		case bondID == touched:
			p.Reason = "You are already bonded with that weapon."
			return result, nil
		}
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		reason, err := pactTurnReason(ctx, database, campaign.ID, pc.ID, encounter, intent.EntryID, bondID, kept)
		if err != nil {
			return nil, err
		}
		if reason != "" {
			p.Reason = reason
			return result, nil
		}
		result.Encounter = encounter
		p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
	}
	p.ExpectedRevision = pactBladeRevision(p.ExpectedRevision, intent.EntryID, old, bondID)
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:content/warlock/invocations/pact-of-the-blade"}
	prior, _ := srd521.LookupWeapon(old)
	ends := "The bond with your " + prior.Name + " ends and that weapon disappears."
	if kept {
		ends = "The bond with your magic " + prior.Name + " ends, and you keep the weapon."
	}
	if intent.EntryID == srd521.PactBladeEnd {
		p.Options = []string{"With a Bonus Action, dismiss your pact weapon. " + ends}
	} else {
		w, _ := srd521.LookupWeapon(intent.EntryID)
		option := "Conjure a " + w.Name + " in your hand"
		if item != nil {
			w, option = item.Weapon, "Touch your "+item.Name
		}
		option = "With a Bonus Action: " + option + " and bond with it. You are proficient with it, it is a Spellcasting Focus, and its attack and damage rolls can use your Charisma modifier."
		if old != "" {
			option += " " + ends
		}
		p.Options = []string{option}
		p.SourceIDs = append(p.SourceIDs, w.SourceID)
	}
	p.Available, p.Reason = true, ""
	return result, nil
}

// pactTurnReason says why the Warlock can't bond or dismiss its bond on this turn of
// the fight, or "". A conjured weapon needs a hand that is free once the weapon of
// the ended bond has disappeared.
func pactTurnReason(ctx context.Context, database statedb.DBTX, campaign, pc uuid.UUID, e *combat.Encounter, entry string, bond uuid.UUID, kept bool) (string, error) {
	switch {
	case e.Reaction != nil && e.Reaction.Pending != nil:
		return "Choose or decline the pending reaction before continuing.", nil
	case !e.Active().Player || e.Active().ID != pc:
		return "Pact of the Blade needs your own encounter turn.", nil
	case !e.Budget.BonusAction:
		return "Your Bonus Action is already spent this turn.", nil
	}
	if _, magic := srd521.PactTouched(entry); magic || entry == srd521.PactBladeEnd {
		return "", nil
	}
	held, err := ReadHeldObjects(ctx, database, campaign, pc, false)
	if err != nil {
		return "", err
	}
	if !kept {
		held.Drop = slices.DeleteFunc(held.Drop, func(h HeldItem) bool { return h.ID == bond })
	}
	held.Unclassified = nil
	if _, err := FreeHand(held, GrapplingHands(e, pc)); err != nil {
		return "Both of your hands are full, and the weapon appears in a hand. Put something away first.", nil
	}
	return "", nil
}

// PactItem is a carried magic weapon that Pact of the Blade may bond.
type PactItem struct {
	Name       string
	Weapon     srd521.Weapon
	Properties []byte
}

// ReadPactItem reads the character's magic weapon with this item ID, or nil when it
// carries none.
func ReadPactItem(ctx context.Context, database statedb.DBTX, campaign, pc, id uuid.UUID, lock bool) (*PactItem, error) {
	query := `SELECT name,properties FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND id=$3 AND quantity=1 AND COALESCE((properties->>'` + ThrownKey + `')::int,0)=0`
	if lock {
		query += " FOR UPDATE"
	}
	var item PactItem
	if err := database.QueryRow(ctx, query, campaign, pc, id).Scan(&item.Name, &item.Properties); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var magic bool
	if item.Weapon, magic = srd521.PactMagicWeapon(item.Properties); !magic {
		return nil, nil
	}
	return &item, nil
}

func pactBladeRevision(base, entry, weapon string, bondID uuid.UUID) string {
	encoded := base + "\x00" + entry + "\x00" + weapon + "\x00" + bondID.String()
	return fmt.Sprintf("pact-blade-v1:%x", sha256.Sum256([]byte(encoded)))
}

// PactBondLapsed reports that the Warlock's pact weapon has been more than 5
// feet away for a minute, by the trusted ruling on the weapon's item: the bond
// ended and the weapon is gone, though the saved bond still names it until the
// Warlock next conjures or dismisses.
func PactBondLapsed(ctx context.Context, database statedb.DBTX, campaign, pc uuid.UUID) (bool, error) {
	_, lapsed, err := readPactBond(ctx, database, campaign, pc)
	return lapsed, err
}

func readPactBond(ctx context.Context, database statedb.DBTX, campaign, pc uuid.UUID) (uuid.UUID, bool, error) {
	var id uuid.UUID
	var properties []byte
	err := database.QueryRow(ctx, `SELECT id,properties FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND jsonb_exists(properties,$3) ORDER BY id LIMIT 1`, campaign, pc, srd521.PactWeaponKey).Scan(&id, &properties)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, err
	}
	now, err := ReadSpellClock(ctx, database, campaign)
	if err != nil {
		return uuid.Nil, false, err
	}
	return id, srd521.DecodePactAway(properties).Lapsed(now), nil
}
