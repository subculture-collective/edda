package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// preparePactBlade previews the owning Warlock's Pact of the Blade: conjure
// the weapon the entry names and bond with it, or "end" to dismiss the bond.
// The conjuring is a Bonus Action, which an encounter's turn would have to
// spend; it is played outside an encounter only. It rolls and writes nothing.
func preparePactBlade(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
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
	p.Reason = "Pact of the Blade needs the isolated Warlock with that invocation."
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
		envelope.Build.Features.PactWeapon = ""
	}
	if reason := srd521.PactBladeReason(envelope.Build, intent.EntryID); reason != "" {
		p.Reason = reason
		return result, nil
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		p.Reason = "Conjuring a pact weapon takes a Bonus Action, which Edda plays only outside an encounter; conjure it before the encounter starts."
		return result, nil
	}
	old := envelope.Build.Features.PactWeapon
	if old == "" {
		bondID = uuid.Nil
	}
	p.ExpectedRevision = pactBladeRevision(p.ExpectedRevision, intent.EntryID, old, bondID)
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:content/warlock/invocations/pact-of-the-blade"}
	if intent.EntryID == srd521.PactBladeEnd {
		w, _ := srd521.LookupWeapon(old)
		p.Options = []string{"Dismiss your pact weapon: the bond with your " + w.Name + " ends and the weapon disappears."}
	} else {
		w, _ := srd521.LookupWeapon(intent.EntryID)
		option := "Conjure a " + w.Name + " in your hand and bond with it: you are proficient with it, it is a Spellcasting Focus, and its attack and damage rolls can use your Charisma modifier."
		if old != "" {
			prior, _ := srd521.LookupWeapon(old)
			option += " The bond with your " + prior.Name + " ends and that weapon disappears."
		}
		p.Options = []string{option}
		p.SourceIDs = append(p.SourceIDs, w.SourceID)
	}
	p.Available, p.Reason = true, ""
	return result, nil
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
