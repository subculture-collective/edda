package engine

import (
	"cmp"
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// saveCaster changes only the fixture's casting or Fighter recovery fields, keeping other
// stored stats (including unknown metadata) intact. The caller owns the lock.
func saveCaster(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, b *srd521.Build, hp int) error {
	b, err := b.Whole()
	if err != nil {
		return err
	}
	// A spell ending or being replaced also retires its saved target history.
	if c := b.Casting; c != nil && c.SpellCohort != nil && c.SpellCohort.Eyebite != nil {
		if c.Concentration == nil || c.Concentration.Spell != srd521.EyebiteSpell || c.Concentration.ID != c.SpellCohort.Eyebite.CastID {
			c.SpellCohort.Eyebite = nil
		}
	}
	// A mixed Wizard casts from a temporary feature build. Persist just the
	// shared casting state and slot ledger, never the temporary class.
	if b.Multiclass != nil && b.Features != nil && b.Class == "wizard" {
		casting, err := json.Marshal(b.Casting)
		if err != nil {
			return err
		}
		spent, err := json.Marshal(b.Features.SlotsSpent)
		if err != nil {
			return err
		}
		return guarded(ctx, tx, `UPDATE player_characters SET hp=$4,stats=jsonb_set(
   jsonb_set(stats,'{srd521,casting}',$1::jsonb),
   '{srd521,multiclass,wizard_slots_spent}',$5::jsonb),updated_at=clock_timestamp()
   WHERE id=$2 AND campaign_id=$3`, casting, actor, campaign, hp, spent)
	}
	// A class feature fixture's or a Monk's rest saves its Hit Dice
	// and feature uses, and an entitled Sorcerer or Wizard its casting state.
	if b.Features != nil || b.Monk != nil {
		if b.Casting != nil {
			c := b.Casting.Concentration
			current := ""
			if c != nil {
				current = c.ID
			}
			if _, err := tx.Exec(ctx, `DELETE FROM concentration_recipients r USING concentration_casts c WHERE r.cast_id=c.id AND c.campaign_id=$1 AND c.caster_id=$2 AND c.spell IN ('bless','shield-of-faith') AND c.id::text<>$3`, campaign, actor, current); err != nil {
				return err
			}
			if c != nil && c.Spell == srd521.BlessSpell {
				if err := saveLinkedConcentration(ctx, tx, campaign, actor, c); err != nil {
					return err
				}
			}
		}
		if err := saveFaithLink(ctx, tx, campaign, actor, b.Casting); err != nil {
			return err
		}

		saved := map[string]any{"hit_dice": b.HitDice, "features": b.Features}
		if b.Monk != nil {
			saved = map[string]any{"hit_dice": b.HitDice, "monk": b.Monk}
		}
		if b.Multi() {
			saved["features"], saved["classes"], saved["expertise"] = b.Features, b.Classes, b.Expertise
		}
		if b.Casting != nil {
			saved["casting"] = b.Casting
		}
		if b.Species != nil {
			saved["species"] = b.Species
		}
		fields, err := json.Marshal(saved)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE player_characters SET hp=$4,stats=jsonb_set(stats,'{srd521}',(stats->'srd521')||$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, fields, actor, campaign, hp)
		return err
	}
	// The feat selection fixture's rest saves its Hit Dice, last Long Rest and
	// Magic Initiate uses; a cast also saves its casting state.
	if b.FeatSelection != nil {
		if err := saveFaithLink(ctx, tx, campaign, actor, b.Casting); err != nil {
			return err
		}
		saved := map[string]any{"hit_dice": b.HitDice, "feat_selection": b.FeatSelection}
		if b.Casting != nil {
			saved["casting"] = b.Casting
		}
		fields, err := json.Marshal(saved)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE player_characters SET hp=$4,stats=jsonb_set(stats,'{srd521}',(stats->'srd521')||$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, fields, actor, campaign, hp)
		return err
	}
	if b.Class == "fighter" {
		fields, err := json.Marshal(map[string]any{"second_wind": b.SecondWind, "hit_dice": b.HitDice, "action_surge_spent": b.ActionSurgeSpent, "last_fighter_long_rest": b.LastFighterLongRest})
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE player_characters SET hp=$4,stats=jsonb_set(stats,'{srd521}',(stats->'srd521')||$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, fields, actor, campaign, hp)
		return err
	}
	// Remove links only for this caster's ended/replaced cast; retain cast identity.
	current := ""
	if b.Casting.Concentration != nil {
		current = b.Casting.Concentration.ID
	}
	if _, err := tx.Exec(ctx, `DELETE FROM concentration_recipients r USING concentration_casts c WHERE r.cast_id=c.id AND c.campaign_id=$1 AND c.caster_id=$2 AND c.id::text<>$3`, campaign, actor, current); err != nil {
		return err
	}
	// One Bless cast identity owns all of its recipient links. A Spirit
	// Guardians cast has none and owns its once-per-turn save rows. Shield of
	// Faith links its one recipient; other concentration stays on the caster's
	// stats.
	if c := b.Casting.Concentration; c != nil && (c.Spell == srd521.BlessSpell || c.SpiritGuardians != nil) {
		if err := saveLinkedConcentration(ctx, tx, campaign, actor, c); err != nil {
			return err
		}
	}
	if c := b.Casting.Concentration; c != nil && c.Spell == "shield-of-faith" && (c.RecipientID != "" || validCastID(c.ID)) {
		if _, err := tx.Exec(ctx, `INSERT INTO concentration_casts(id,campaign_id,caster_id,started_at,expires_at) VALUES($1,$2,$3,$4,$5) ON CONFLICT(id) DO NOTHING`, c.ID, campaign, actor, c.StartedAt, c.ExpiresAt); err != nil {
			return err
		}
		recipient := actor.String()
		if c.RecipientID != "" {
			recipient = c.RecipientID
		}
		if _, err := tx.Exec(ctx, `INSERT INTO concentration_recipients(cast_id,recipient_id) VALUES($1,$2) ON CONFLICT(cast_id,recipient_id) DO NOTHING`, c.ID, recipient); err != nil {
			return err
		}
	}
	casting, err := json.Marshal(b.Casting)
	if err != nil {
		return err
	}
	// jsonb concatenation preserves unknown casting fields. Set nil pointers
	// explicitly so ending an effect removes the former saved concentration.
	var fields map[string]any
	if err := json.Unmarshal(casting, &fields); err != nil {
		return err
	}
	fields["concentration"] = b.Casting.Concentration
	casting, err = json.Marshal(fields)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE player_characters SET hp=$1,stats=jsonb_set(jsonb_set(stats,'{srd521,casting}',COALESCE(stats#>'{srd521,casting}','{}'::jsonb)||$2::jsonb),'{srd521,hit_dice}',to_jsonb($3::int)),updated_at=clock_timestamp() WHERE id=$4 AND campaign_id=$5`, hp, casting, b.HitDice, actor, campaign)
	return err
}

func saveSpellClock(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, now int) error {
	_, err := tx.Exec(ctx, `INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,$3,$4,$5) ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=EXCLUDED.hour,minute=EXCLUDED.minute,second=EXCLUDED.second,updated_at=clock_timestamp()`, campaign, now/86400+1, (now/3600)%24, (now/60)%60, now%60)
	if err != nil {
		return err
	}
	if err := db.ExpireAid(ctx, tx, campaign); err != nil {
		return err
	}
	if err := db.ExpireTimedConditions(ctx, tx, campaign); err != nil {
		return err
	}
	return db.ExpirePotions(ctx, tx, campaign)
}

// Old self-only saves accepted opaque effect IDs before normalized persistence.
func validCastID(id string) bool { _, err := uuid.Parse(id); return err == nil }

// applyResourceful runs only after the rest owner emitted LongRestCompleted.
// Preparation locked both characters and verified the recipient lacks the flag.
// It returns the receipt's sentence about the gain.
func applyResourceful(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, actor domain.PlayerCharacter, recipient uuid.UUID) (string, error) {
	held, err := srd521.DecodeHeroicInspiration(actor.Stats)
	if err != nil {
		return "", ErrActionRefresh
	}
	var other *bool
	if recipient != uuid.Nil {
		other = new(bool)
	}
	gain := srd521.GainHeroicInspiration(held, other)
	if gain.Lost {
		return " You already hold Heroic Inspiration, so Resourceful adds none.", nil
	}
	id, text := actor.ID, " You gain Heroic Inspiration (Resourceful)."
	if gain.Transferred {
		id, text = recipient, " Your party member gains Heroic Inspiration (Resourceful)."
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats||'{"srd521_heroic_inspiration":true}'::jsonb,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND user_id=$3 AND status='active' AND COALESCE(stats->>'srd521_heroic_inspiration','false')='false'`, id, campaign, actor.UserID)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", ErrActionRefresh
	}
	return text, nil
}

// saveFaithLink links the creature a live Shield of Faith surrounds, whose Armor
// Class is read from the link: the caster, or the one it chose.
func saveFaithLink(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, casting *srd521.CastingBuild) error {
	if casting == nil || casting.Concentration == nil || casting.Concentration.Spell != srd521.ShieldOfFaithSpell {
		return nil
	}
	linked := *casting.Concentration
	linked.RecipientIDs = []string{cmp.Or(linked.RecipientID, actor.String())}
	return saveLinkedConcentration(ctx, tx, campaign, actor, &linked)
}

func saveLinkedConcentration(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, c *srd521.Concentration) error {
	if _, err := tx.Exec(ctx, `INSERT INTO concentration_casts(id,campaign_id,caster_id,started_at,expires_at,spell) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(id) DO NOTHING`, c.ID, campaign, actor, c.StartedAt, c.ExpiresAt, c.Spell); err != nil {
		return err
	}
	for _, recipient := range c.RecipientIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO concentration_recipients(cast_id,recipient_id) VALUES($1,$2) ON CONFLICT(cast_id,recipient_id) DO NOTHING`, c.ID, recipient); err != nil {
			return err
		}
	}
	return nil
}

// spendHitDie takes away one of a character's largest unspent Hit Point Dice
// and returns its size.
func spendHitDie(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID) (int, error) {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, actor, campaign).Scan(&stats); err != nil {
		return 0, err
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return 0, err
	}
	b := &envelope.Build
	sides := srd521.SpendLargestHitDie(b)
	if sides == 0 {
		return 0, ErrActionRefresh
	}
	saved := map[string]any{"hit_dice": b.HitDice}
	if b.Multi() {
		saved["classes"] = b.Classes
	}
	fields, err := json.Marshal(saved)
	if err != nil {
		return 0, err
	}
	return sides, guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521}',stats->'srd521'||$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, fields, actor, campaign)
}
