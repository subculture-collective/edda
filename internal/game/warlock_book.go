package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// prepareWarlockBook previews writing a name on the page of the Warlock's Book
// of Shadows or erasing one (Gift of the Protectors). With the Warlock's
// permission a creature takes an action to write its own name: the Warlock itself,
// another character of its owner, or a willing creature beside the Warlock that has a
// language. Erasing is the Warlock's Magic action. Both take place outside an
// encounter, whose turns Edda doesn't charge for them. It rolls and writes
// nothing.
func prepareWarlockBook(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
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
	p.Reason = "Gift of the Protectors needs a Warlock that chose it."
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || envelope.Build == nil || envelope.Build.Features == nil {
		return result, nil
	}
	if reason := srd521.BookPageReason(envelope.Build, sheet, intent.EntryID); reason != "" {
		p.Reason = reason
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
	action, character, _ := srd521.ParseBookEntry(intent.EntryID)
	named := "a creature"
	switch {
	case action == srd521.BookErase:
		names, err := BookNames(ctx, database, campaign.ID, []string{character})
		if err != nil {
			return nil, err
		}
		named = names[character]
	case character != "":
		if named, err = BookCharacter(ctx, database, campaign.ID, pc, character); err != nil {
			return nil, err
		}
		if named == "" {
			p.Reason = "Only you, the characters you own and a creature beside you can write on the page."
			return result, nil
		}
	default:
		if err := bookWriters(ctx, database, campaign, pc, envelope.Build.Features.BookNames, result, lock); err != nil {
			return nil, err
		}
		if len(p.Targets) == 0 {
			p.Reason = "Nobody here can write another name on the page."
			return result, nil
		}
	}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:content/warlock/invocations/gift-of-the-protectors", "srd-5.2.1:content/warlock/invocations/pact-of-the-tome"}
	if action == srd521.BookWrite {
		p.Options = []string{"With your permission " + named + " takes an action to write its name on the page of your Book of Shadows (" + capacityText(sheet, envelope.Build) + "). When a named creature is reduced to 0 Hit Points without being killed outright, it drops to 1 Hit Point instead, once until you finish a Long Rest."}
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

// bookWriters offers whoever can write a name now that isn't on the page: the Warlock, its
// owner's other characters, and each creature within reach, which has to be willing and to
// have a language.
func bookWriters(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, written []string, result *StoredAction, lock bool) error {
	offer := func(id uuid.UUID, label, unable string) {
		if !slices.Contains(written, id.String()) {
			result.Preview.Targets = append(result.Preview.Targets, ActionTarget{ID: id, Label: label, UnavailableReason: unable})
		}
	}
	offer(pc.ID, "Yourself", "")
	rows, err := database.Query(ctx, `SELECT id,name FROM player_characters WHERE campaign_id=$1 AND user_id=$2 AND id<>$3 AND status='active' ORDER BY name,id`, campaign.ID, pc.UserID, pc.ID)
	if err != nil {
		return err
	}
	var id uuid.UUID
	var name string
	if _, err := pgx.ForEachRow(rows, []any{&id, &name}, func() error { offer(id, name, ""); return nil }); err != nil {
		return err
	}
	creatures, err := readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{rangeFeet: srd521.BookWriteFeet}, lock)
	if err != nil || len(creatures) == 0 {
		return err
	}
	facts, err := readRuledSpellFacts(ctx, database, campaign.ID, pc.ID)
	if err != nil {
		return err
	}
	for _, c := range creatures {
		unable := ""
		if f, ok := facts[c.ID]; ok && !f.block.monster.WritesItsName() {
			unable = "It has no language to write its name in."
		} else if f, ok := parseSpellTarget(c.Raw, pc.ID, pc.CurrentLocationID, true); !ok || !*f.Willing {
			unable = "It isn't willing. The question about who is here says who is."
		}
		offer(c.ID, c.Name, unable)
	}
	encoded, err := json.Marshal([]any{result.Preview.ExpectedRevision, creatures, result.Preview.Targets})
	if err != nil {
		return err
	}
	result.Preview.ExpectedRevision = fmt.Sprintf("book-v1:%x", sha256.Sum256(encoded))
	return nil
}

// CanWriteInBook reports an offered writer of the page.
func (s *StoredAction) CanWriteInBook(id uuid.UUID) bool {
	return slices.ContainsFunc(s.Preview.Targets, func(t ActionTarget) bool { return t.ID == id && t.UnavailableReason == "" })
}

// bookActions lists what the Warlock can do with the page of its Book of Shadows: have a
// name written while there is room, and erase each that is there.
func bookActions(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, stats []byte, sheet *srd521.CharacterSheet) ([]srd521.ClassAction, error) {
	var stored struct {
		Build *srd521.Build `json:"srd521"`
	}
	if !srd521.HasFeature(sheet, srd521.FeatureGiftOfTheProtectors) || json.Unmarshal(stats, &stored) != nil || !srd521.BookPresent(stored.Build) {
		return nil, nil
	}
	written := stored.Build.Features.BookNames
	var out []srd521.ClassAction
	if len(written) < srd521.BookCapacity(sheet) {
		out = append(out, srd521.ClassAction{Kind: srd521.WarlockBookAction, EntryID: srd521.BookWrite,
			Label: "Gift of the Protectors: let someone write its name in your Book of Shadows (" + capacityText(sheet, stored.Build) + ", outside a fight)"})
	}
	names, err := BookNames(ctx, database, campaign, written)
	if err != nil {
		return nil, err
	}
	for _, id := range written {
		out = append(out, srd521.ClassAction{Kind: srd521.WarlockBookAction, EntryID: srd521.BookErase + "/" + id,
			Label: "Gift of the Protectors: erase " + names[id] + "'s name from the page (Magic action, outside a fight)"})
	}
	return out, nil
}

// BookNames are the names on the page by ID, of characters and creatures.
func BookNames(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, written []string) (map[string]string, error) {
	out := make(map[string]string, len(written))
	for _, id := range written {
		out[id] = "someone"
	}
	if len(written) == 0 {
		return out, nil
	}
	rows, err := database.Query(ctx, `SELECT id::text,name FROM player_characters WHERE campaign_id=$1 AND id::text=ANY($2) UNION ALL SELECT id::text,name FROM npcs WHERE campaign_id=$1 AND id::text=ANY($2)`, campaign, written)
	if err != nil {
		return nil, err
	}
	var id, name string
	_, err = pgx.ForEachRow(rows, []any{&id, &name}, func() error { out[id] = strings.TrimSpace(name); return nil })
	return out, err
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
