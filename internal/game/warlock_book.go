package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// prepareWarlockBook previews writing a name on the page of the Warlock's Book
// of Shadows or erasing one (Gift of the Protectors). With the Warlock's
// permission a creature takes an action to write its own name; the fixture
// gives that permission to the owner's own characters and doesn't spend the
// writer's action. Erasing is a Magic action. Both take place outside an
// encounter, whose turns Edda doesn't charge for them. It rolls and writes
// nothing.
func prepareWarlockBook(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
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
	p.Reason = "Gift of the Protectors needs the isolated Warlock that chose it."
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || envelope.Build == nil || envelope.Build.Class != "warlock" || envelope.Build.Features == nil {
		return result, nil
	}
	if reason := srd521.BookPageReason(envelope.Build, sheet, intent.EntryID); reason != "" {
		p.Reason = reason
		return result, nil
	}
	action, character, _ := srd521.ParseBookEntry(intent.EntryID)
	named, err := BookCharacter(ctx, database, campaign.ID, pc, character)
	if err != nil {
		return nil, err
	}
	if named == "" {
		p.Reason = "Only you and the characters you own can have their names written on the page."
		return result, nil
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		p.Reason = "Writing on or erasing from the page takes an action, which Edda plays only outside an encounter; do it before the encounter starts."
		return result, nil
	}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:content/warlock/invocations/gift-of-the-protectors", "srd-5.2.1:content/warlock/invocations/pact-of-the-tome"}
	if action == srd521.BookWrite {
		p.Options = []string{"With your permission " + named + " writes its name on the page of your Book of Shadows (" + capacityText(sheet, envelope.Build) + "). When a named creature is reduced to 0 Hit Points but not killed outright it drops to 1 Hit Point instead, once until you finish a Long Rest."}
	} else {
		p.Options = []string{"Magic action: you touch " + named + "'s name on the page and erase it."}
	}
	p.Available, p.Reason = true, ""
	return result, nil
}

// capacityText says how many names the page holds and has.
func capacityText(sheet *srd521.CharacterSheet, b *srd521.Build) string {
	return fmt.Sprintf("%d of %d names written", len(b.Features.BookNames), srd521.BookCapacity(sheet))
}

// BookCharacter is the name of the character a page entry names when it is the
// Warlock itself or another character of the Warlock's owner in the campaign,
// or "".
func BookCharacter(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, character string) (string, error) {
	id, err := uuid.Parse(character)
	if err != nil {
		return "", nil
	}
	var name string
	err = database.QueryRow(ctx, `SELECT name FROM player_characters WHERE id=$1 AND campaign_id=$2 AND user_id=$3`, id, campaign, pc.UserID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return name, err
}
