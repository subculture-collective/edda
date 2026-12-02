package engine

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// resolveRage enters or extends the player's Rage in the active encounter,
// whose Bonus Action the caller already spent. Entering saves one spent use.
// An entry "pounce-N" also moves N feet toward the foe (Instinctive Pounce).
func resolveRage(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, actionID uuid.UUID, entry string) (*srd521.RageReceipt, error) {
	pounce, ok := srd521.ParsePounceEntry(entry)
	if encounter == nil || encounter.Status != "active" || !ok || (pounce > 0 && !srd521.HasFeature(sheet, srd521.FeatureInstinctivePounce)) {
		return nil, ErrActionRefresh
	}
	if r := encounter.PlayerRage(); r != nil {
		if pounce > 0 {
			return nil, ErrActionRefresh
		}
		receipt, err := srd521.ExtendRage(r, sheet, encounter.Round)
		if err != nil {
			return nil, ErrActionRefresh
		}
		return receipt, nil
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	state, receipt, err := srd521.EnterRage(&envelope.Build, sheet, actionID.String(), encounter.Round)
	if err != nil {
		return nil, ErrActionRefresh
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,rage_spent}',to_jsonb($1::int)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, envelope.Build.Features.RageSpent, pc.ID, campaignID); err != nil {
		return nil, err
	}
	encounter.StartRage(state)
	// Mindless Rage: entering the Rage ends Charmed and Frightened outright
	// rather than suspending them, so ending the Rage restores neither.
	if state.Mindless {
		ended, err := EndConditionsByEffect(ctx, tx, campaignID, pc.ID, encounter, srd521.ConditionEndEvent{Source: srd521.MindlessRageSource, Conditions: []string{srd521.ConditionCharmed, srd521.ConditionFrightened}})
		if err != nil {
			return nil, err
		}
		if ended != nil && len(ended.Ended) > 0 {
			receipt.ConditionsEnded = ended.Ended
			receipt.SourceIDs = append(receipt.SourceIDs, srd521.MindlessRageSource)
		}
	}
	// A Barbarian can't maintain Concentration while Raging: entering a Rage
	// ends the saved Concentration through the shared lifecycle. It rolls no
	// save and changes nothing for a caster that holds none.
	if _, err := applyConcentrationEvents(ctx, tx, campaignID, pc.ID, pc.HP, []srd521.ConcentrationEvent{{Kind: srd521.ConcentrationRage}}, encounter, nil); err != nil {
		return nil, err
	}
	if pounce > 0 {
		if err := encounter.Pounce(pounce); err != nil {
			return nil, ErrActionRefresh
		}
		receipt.PounceFeet = pounce
		receipt.SourceIDs = append(receipt.SourceIDs, srd521.PounceSource)
	}
	return receipt, nil
}

// recoverOnInitiative applies what rolling Initiative gives back: Persistent
// Rage's Rage uses when entry chooses it, and Archdruid's Wild Shape use when
// none remains. It saves the ledger and returns nil when nothing changed.
func recoverOnInitiative(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, entry string) (*srd521.InitiativeRecovery, error) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	b := &envelope.Build
	r := &srd521.InitiativeRecovery{RulesVersion: "srd-5.2.1", Kind: "initiative-recovery", SourceIDs: []string{}}
	switch entry {
	case "", srd521.UncannyMetabolismEntry:
	case srd521.PersistentRageEntry:
		change, err := srd521.ApplyPersistentRage(b, sheet)
		if err != nil {
			return nil, ErrActionRefresh
		}
		r.Rage = change
		r.SourceIDs = append(r.SourceIDs, "srd-5.2.1:content/barbarian/persistent-rage")
	default:
		return nil, nil
	}
	if r.WildShape = srd521.ApplyArchdruid(b, sheet); r.WildShape != nil {
		r.SourceIDs = append(r.SourceIDs, "srd-5.2.1:content/druid/archdruid")
	}
	if r.Focus = srd521.PerfectFocus(sheet, entry == srd521.UncannyMetabolismEntry); r.Focus != nil {
		// One guarded write: it commits only while the saved count still is
		// the one the preview read.
		spentBefore := srd521.FocusPoints(sheet.MonkLevel) - r.Focus.Before
		tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,focus_spent}',to_jsonb($4::int)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND COALESCE((stats#>>'{srd521,monk,focus_spent}')::int,0)=$3::int`, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID), spentBefore, srd521.FocusPoints(sheet.MonkLevel)-r.Focus.After)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
		r.SourceIDs = append(r.SourceIDs, "srd-5.2.1:content/monk/perfect-focus")
	}
	if r.Fate = srd521.RecoverFateOnInitiative(b); r.Fate != nil {
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats#-'{srd521,feat_selection,fate_spent}',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID); err != nil {
			return nil, err
		}
		r.SourceIDs = append(r.SourceIDs, "srd-5.2.1:content/feats/boon-of-fate")
	}
	if r.Rage == nil && r.WildShape == nil && r.Focus == nil && r.Fate == nil {
		return nil, nil
	}
	// Only the changed counters are merged; other saved fields stay.
	changed := map[string]any{}
	if r.Rage != nil {
		changed["rage_spent"], changed["persistent_rage_used"] = b.Features.RageSpent, true
	}
	if r.WildShape != nil {
		changed["wild_shape_spent"] = b.Features.WildShapeSpent
	}
	if len(changed) == 0 {
		return r, nil
	}
	features, err := json.Marshal(changed)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features}',(stats->'srd521'->'features')||$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, features, pc.ID, campaignID); err != nil {
		return nil, err
	}
	return r, nil
}
