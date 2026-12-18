package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// DismissJump ends one cast for all its recipients, even if they moved away
// or the caster took off the ring. Only cast IDs are offered to the player.
const DismissJump = "jump-dismiss"

func prepareJumpDismissal(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: pc.ID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	p.Intent = intent
	result := &StoredAction{Preview: p, JumpCasts: make(map[uuid.UUID][]uuid.UUID)}
	if !p.Available {
		return result, nil
	}
	p.Available, p.Modifier, p.Reason = false, nil, "You have no active Jump cast to dismiss."
	if intent != (ActionIntent{ActorID: pc.ID, Kind: DismissJump}) {
		return result, nil
	}
	if result.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,stats FROM player_characters
 WHERE campaign_id=$1 AND user_id=$2 AND stats->'`+srd521.RangerEffectsKey+`'
 @> jsonb_build_array(jsonb_build_object('spell','jump','caster_id',$3::text))
 ORDER BY id`+locking, campaign.ID, pc.UserID, pc.ID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var stats []byte
		if err := rows.Scan(&id, &stats); err != nil {
			return nil, err
		}
		effects, err := srd521.DecodeRangerEffects(stats)
		if err != nil {
			return result, nil
		}
		for _, effect := range effects {
			if effect.Spell != srd521.JumpSpell || effect.CasterID != pc.ID.String() {
				continue
			}
			cast, err := uuid.Parse(effect.CastID)
			if err != nil || cast == uuid.Nil || cast.String() != effect.CastID {
				continue
			}
			span := srd521.EffectSpan{CastID: effect.CastID, CasterID: effect.CasterID, Spell: effect.Spell, RecipientID: id.String(), StartedAt: effect.StartedAt, ExpiresAt: effect.ExpiresAt}
			// PrepareStoredAction checks the caster's current conditions for all intents.
			if _, err := srd521.DismissSpan([]srd521.EffectSpan{span}, effect.CastID, pc.ID.String(), false, result.Clock); err != nil {
				continue
			}
			if len(result.JumpCasts[cast]) == 0 {
				p.Targets = append(p.Targets, ActionTarget{ID: cast, Label: fmt.Sprintf("Jump cast at %s (%s)", FormatCampaignTime(effect.StartedAt), effect.CastID[:8])})
			}
			result.JumpCasts[cast] = append(result.JumpCasts[cast], id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(result.JumpCasts) == 0 {
		return result, nil
	}
	raw, err := json.Marshal([]any{p.ExpectedRevision, result.Clock, encounter, p.Targets, result.JumpCasts})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("jump-dismiss-v1:%x", sha256.Sum256(raw))
	p.SourceIDs = []string{"srd-5.2.1:content/spells/jump"}
	p.Options = []string{"End one Jump cast for all its recipients. No action or spell slot required."}
	p.CostStatus, p.Available, p.Reason = "fixture-only", true, ""
	return result, nil
}

// privateJumpTarget handles an otherwise known creature whose willingness
// is privately ruled. Preserve the ordinary range, path and visibility checks.
// Missing or malformed willingness never authorizes even a no-effect cast.
func privateJumpTarget(raw []byte, caster uuid.UUID, location *uuid.UUID) (spellTargetFacts, bool, bool) {
	var fields map[string]json.RawMessage
	if !exactFields(raw, append(slices.Clone(spellTargetKeys), "willing_hidden")...) || json.Unmarshal(raw, &fields) != nil || string(fields["willing_hidden"]) != "true" {
		return spellTargetFacts{}, false, false
	}
	delete(fields, "willing_hidden")
	ordinary, err := json.Marshal(fields)
	if err != nil {
		return spellTargetFacts{}, false, false
	}
	f, ok := parseSpellTarget(ordinary, caster, location, false)
	if !ok {
		return spellTargetFacts{}, false, false
	}
	invalid := !*f.Willing
	// Offer the same public choice for either private outcome.
	*f.Willing = true
	return f, invalid, true
}
