package engine

import (
	"bytes"
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// A level, or a choice of a character with several classes, can change any part
// of the record, so these save it as a whole.

// classRecord is the saved srd521 record of stats with b in it. What this
// version of Edda doesn't know in the record stays.
func classRecord(stats []byte, b *srd521.Build) ([]byte, error) {
	var saved struct {
		Known srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &saved); err != nil {
		return nil, err
	}
	var whole map[string]json.RawMessage
	if err := json.Unmarshal(stats, &whole); err != nil {
		return nil, err
	}
	record, err := jsonObject(whole["srd521"])
	if err != nil {
		return nil, err
	}
	var known [2]map[string]any
	for i, build := range []*srd521.Build{&saved.Known, b} {
		raw, err := json.Marshal(build)
		if err != nil {
			return nil, err
		}
		if known[i], err = jsonObject(raw); err != nil {
			return nil, err
		}
	}
	changeObject(record, known[0], known[1])
	// Whether the spellbook is at hand is read each time (game.WithSpellbook).
	if features, ok := record["features"].(map[string]any); ok {
		if book, ok := features["spellbook"].(map[string]any); ok {
			delete(book, "away")
		}
	}
	return json.Marshal(record)
}

func jsonObject(raw []byte) (map[string]any, error) {
	out := map[string]any{}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	return out, decoder.Decode(&out)
}

// changeObject gives saved the fields of after and takes away those that before
// had and after has not.
func changeObject(saved, before, after map[string]any) {
	for key := range before {
		if _, kept := after[key]; !kept {
			delete(saved, key)
		}
	}
	for key, value := range after {
		next, object := value.(map[string]any)
		held, was := saved[key].(map[string]any)
		if !object || !was {
			saved[key] = value
			continue
		}
		old, _ := before[key].(map[string]any)
		changeObject(held, old, next)
	}
}

// confirmClassChoice settles one choice between levels of a character with
// several classes.
func confirmClassChoice(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, b *srd521.Build, receipt *srd521.CreationChoiceReceipt) (*srd521.CreationChoiceReceipt, error) {
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, ErrActionRefresh
	}
	again, next, err := srd521.ResolveClassChoice(b, sheet, pc.Level, receipt.Kind, receipt.Choice)
	if err != nil || again.Reason != receipt.Reason {
		return nil, ErrActionRefresh
	}
	record, err := classRecord(pc.Stats, next)
	if err != nil {
		return nil, err
	}
	var updated []byte
	if err := tx.QueryRow(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 RETURNING stats`,
		db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID), record).Scan(&updated); err != nil {
		return nil, err
	}
	if _, err := srd521.Project(updated, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err != nil {
		return nil, ErrActionRefresh
	}
	if receipt.Kind == srd521.ChooseWarlock && next.Features.PactWeapon == "" {
		if err := unmarkPactWeapon(ctx, tx, campaignID, pc.ID); err != nil {
			return nil, err
		}
	}
	if receipt.Kind == srd521.ChooseRangerDeft {
		again.Choice, again.Reason = "", "Deft Explorer choices recorded."
	}
	return again, nil
}
