package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

func prepareHeroicWarrior(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	p, err := prepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"}, true)
	if err != nil {
		return nil, err
	}
	p.Intent = intent
	out := &StoredAction{Preview: p}
	if !p.Available {
		return out, nil
	}
	p.Available = false
	p.Modifier = nil
	p.Options = nil
	p.SourceIDs = nil
	p.Reason = "Heroic Warrior is optional at the start of your own Champion turn in combat, only while you lack Heroic Inspiration."
	if pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil || intent.Load != nil || intent.Craft != nil || (intent.EntryID != srd521.HeroicWarriorGain && intent.EntryID != srd521.HeroicWarriorDecline) {
		return out, nil
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !srd521.HasHeroicWarrior(sheet) {
		return out, nil
	}
	held, err := srd521.DecodeHeroicInspiration(pc.Stats)
	if err != nil || held {
		return out, nil
	}
	w, err := srd521.DecodeHeroicWarriorWindow(pc.Stats)
	if err != nil || w == nil {
		return out, nil
	}
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if enc == nil || enc.Status != "active" || enc.AlertSwap || !enc.Active().Player || enc.Active().ID != pc.ID || enc.TurnIdentity() != w.Turn {
		return out, nil
	}
	var latest int
	if err := database.QueryRow(ctx, `SELECT COALESCE(MAX(turn_number),0) FROM session_logs WHERE campaign_id=$1`, campaign.ID).Scan(&latest); err != nil {
		return nil, err
	}
	if latest != w.HistoryTurn {
		p.Reason = "The start-of-turn chance has passed. Heroic Warrior must be chosen before another action is committed."
		return out, nil
	}
	data, err := json.Marshal([]any{p.ExpectedRevision, w, intent})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("heroic-warrior-v1:%x", sha256.Sum256(data))
	p.Available = true
	p.Reason = ""
	p.Options = []string{srd521.ResolveHeroicWarrior(*w, intent.EntryID).Reason}
	p.CostStatus = "once"
	p.SourceIDs = []string{srd521.HeroicWarriorSource}
	out.Encounter = enc
	out.HeroicWarrior = w
	return out, nil
}
