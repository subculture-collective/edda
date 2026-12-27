package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// resolvePactBlade bonds the locked Warlock with a newly conjured weapon or a magic
// weapon it carries, or dismisses its bond. A weapon conjured earlier disappears
// either way, and the bonded one is an inventory item marked as the pact weapon.
func resolvePactBlade(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, entry string) (*srd521.PactBladeReceipt, error) {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)).Scan(&stats); err != nil {
		return nil, err
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil || envelope.Build.Features == nil {
		return nil, ErrActionRefresh
	}
	lapsed, err := game.PactBondLapsed(ctx, tx, campaignID, pc.ID)
	if err != nil {
		return nil, err
	}
	if lapsed {
		envelope.Build.Features.PactWeapon, envelope.Build.Features.PactMagic = "", false
	}
	touched, magic := srd521.PactTouched(entry)
	var item game.PactItem
	if magic {
		read, err := game.ReadPactItem(ctx, tx, campaignID, pc.ID, touched, true)
		if err != nil {
			return nil, err
		}
		if read == nil {
			return nil, ErrActionRefresh
		}
		item = *read
	}
	receipt, err := srd521.BondPactWeapon(&envelope.Build, entry, item.Properties, item.Name)
	if err != nil {
		return nil, ErrActionRefresh
	}
	if err := savePactFeatures(ctx, tx, campaignID, pc.ID, envelope.Build.Features); err != nil {
		return nil, err
	}
	if err := unmarkPactWeapon(ctx, tx, campaignID, pc.ID); err != nil {
		return nil, err
	}
	switch {
	case magic:
		return receipt, guarded(ctx, tx, `UPDATE items SET properties=properties||$4::jsonb,updated_at=clock_timestamp() WHERE campaign_id=$1 AND player_character_id=$2 AND id=$3`, campaignID, pc.ID, touched, fmt.Sprintf(`{%q:true,%q:true}`, srd521.PactWeaponKey, srd521.PactMagicKey))
	case receipt.Weapon != "":
		return receipt, conjurePactWeapon(ctx, tx, campaignID, pc.ID, receipt.Weapon)
	}
	return receipt, nil
}

// savePactFeatures saves the Warlock's feature ledger.
func savePactFeatures(ctx context.Context, tx pgx.Tx, campaignID, pcID uuid.UUID, features *srd521.FeatureFixture) error {
	saved, err := json.Marshal(features)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, db.ToPgUUID(pcID), db.ToPgUUID(campaignID), saved)
	return err
}

// unmarkPactWeapon ends the bond on the Warlock's items: a conjured weapon disappears,
// and a magic weapon stays without its mark.
func unmarkPactWeapon(ctx context.Context, tx pgx.Tx, campaignID, pcID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `DELETE FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND jsonb_exists(properties,$3) AND NOT jsonb_exists(properties,$4)`, db.ToPgUUID(campaignID), db.ToPgUUID(pcID), srd521.PactWeaponKey, srd521.PactMagicKey); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE items SET properties=properties-$3::text[],updated_at=clock_timestamp() WHERE campaign_id=$1 AND player_character_id=$2 AND jsonb_exists(properties,$4)`, db.ToPgUUID(campaignID), db.ToPgUUID(pcID), []string{srd521.PactWeaponKey, srd521.PactMagicKey, srd521.PactAwayKey}, srd521.PactMagicKey)
	return err
}

// conjurePactWeapon puts a conjured weapon of this kind in the Warlock's hand.
func conjurePactWeapon(ctx context.Context, tx pgx.Tx, campaignID, pcID uuid.UUID, id string) error {
	w, _ := srd521.LookupWeapon(id)
	properties, err := json.Marshal(map[string]any{"srd521_id": w.ID, srd521.PactWeaponKey: true})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties,equipped,quantity) VALUES($1,$2,$3,'weapon','common',$4,true,1)`, db.ToPgUUID(campaignID), db.ToPgUUID(pcID), w.Name+" (pact weapon)", properties)
	return err
}

// confirmWarlockChoice saves a Warlock choice the locked row still allows:
// the invocations, prepared spells and replacement levels, and the pact
// weapon when the choice ended its bond.
func confirmWarlockChoice(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, receipt *srd521.CreationChoiceReceipt) (*srd521.CreationChoiceReceipt, error) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, ErrActionRefresh
	}
	again, next, err := srd521.ResolveWarlockChoice(&envelope.Build, sheet, receipt.Choice)
	if err != nil || again.Reason != receipt.Reason {
		return nil, ErrActionRefresh
	}
	if next.Casting != nil {
		casting, err := json.Marshal(next.Casting)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID), casting); err != nil {
			return nil, err
		}
	}
	if err := savePactFeatures(ctx, tx, campaignID, pc.ID, next.Features); err != nil {
		return nil, err
	}
	if next.Features.PactWeapon == "" {
		return again, unmarkPactWeapon(ctx, tx, campaignID, pc.ID)
	}
	return again, nil
}

// endPactBondAtDeath ends the Warlock's bond when it dies: a conjured pact weapon
// disappears with it. A character with no bond is untouched.
func endPactBondAtDeath(ctx context.Context, tx pgx.Tx, campaignID, pcID uuid.UUID) error {
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats#-'{srd521,features,pact_weapon}'#-'{srd521,features,pact_magic}',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND stats#>>'{srd521,features,pact_weapon}' IS NOT NULL`, db.ToPgUUID(pcID), db.ToPgUUID(campaignID))
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return unmarkPactWeapon(ctx, tx, campaignID, pcID)
}

// confirmClericChoice saves a Cleric choice the locked row still allows: the
// prepared spells, the cantrip replacement level and the rest the spells were
// last prepared after.
func confirmClericChoice(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, receipt *srd521.CreationChoiceReceipt) (*srd521.CreationChoiceReceipt, error) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, ErrActionRefresh
	}
	again, next, err := srd521.ResolveClericChoice(&envelope.Build, sheet, receipt.Choice)
	if err != nil || again.Reason != receipt.Reason {
		return nil, ErrActionRefresh
	}
	spells, err := json.Marshal(next.Casting.SpellCohort.Spells)
	if err != nil {
		return nil, err
	}
	rest, err := json.Marshal(next.Features.SpellsPreparedRest)
	if err != nil {
		return nil, err
	}
	// Only the three entries change, so unknown build metadata is preserved.
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(jsonb_set(jsonb_set(stats,'{srd521,casting,spell_cohort,spells}',$3::jsonb),'{srd521,features,cleric_cantrip_replaced_at}',to_jsonb($4::int)),'{srd521,features,spells_prepared_rest}',$5::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID), spells, next.Features.ClericCantripReplacedAt, rest); err != nil {
		return nil, err
	}
	return again, nil
}

// confirmDruidChoice saves a Druid choice the locked row still allows: the
// prepared spells, the cantrip replacement level and the rest the spells were
// last replaced after.
func confirmDruidChoice(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, receipt *srd521.CreationChoiceReceipt) (*srd521.CreationChoiceReceipt, error) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, ErrActionRefresh
	}
	again, next, err := srd521.ResolveDruidChoice(&envelope.Build, sheet, receipt.Choice)
	if err != nil || again.Reason != receipt.Reason {
		return nil, ErrActionRefresh
	}
	spells, err := json.Marshal(next.Casting.SpellCohort.Spells)
	if err != nil {
		return nil, err
	}
	rest, err := json.Marshal(next.Features.DruidPreparedRest)
	if err != nil {
		return nil, err
	}
	// Only the three entries change, so unknown build metadata is preserved.
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(jsonb_set(jsonb_set(stats,'{srd521,casting,spell_cohort,spells}',$3::jsonb),'{srd521,features,druid_cantrip_replaced_at}',to_jsonb($4::int)),'{srd521,features,druid_prepared_rest}',$5::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID), spells, next.Features.DruidCantripReplacedAt, rest); err != nil {
		return nil, err
	}
	return again, nil
}

// confirmSorcererChoice saves a Sorcerer choice the locked row still allows:
// the choice is resolved again against the row, and only the prepared spells
// and the two replacement levels are written.
func confirmSorcererChoice(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, receipt *srd521.CreationChoiceReceipt) (*srd521.CreationChoiceReceipt, error) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, ErrActionRefresh
	}
	again, next, err := srd521.ResolveSorcererChoice(&envelope.Build, sheet, receipt.Choice)
	if err != nil || again.Reason != receipt.Reason {
		return nil, ErrActionRefresh
	}
	spells, err := json.Marshal(next.Casting.SpellCohort.Spells)
	if err != nil {
		return nil, err
	}
	metamagic, err := json.Marshal(append([]string{}, next.Features.Metamagic...))
	if err != nil {
		return nil, err
	}
	// Only these entries change, so unknown build metadata is preserved.
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(jsonb_set(jsonb_set(jsonb_set(stats,'{srd521,casting,spell_cohort,spells}',$3::jsonb),'{srd521,features,sorcerer_cantrip_replaced_at}',to_jsonb($4::int)),'{srd521,features,sorcerer_spell_replaced_at}',to_jsonb($5::int)),'{srd521,features,metamagic}',$6::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID), spells, next.Features.SorcererCantripReplacedAt, next.Features.SorcererSpellReplacedAt, metamagic); err != nil {
		return nil, err
	}
	return again, nil
}

// confirmBardChoice saves a Bard choice the locked row still allows: the
// choice is resolved again against the row, and only the prepared spells, the
// Magical Discoveries spells and the replacement levels are written.
func confirmBardChoice(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, receipt *srd521.CreationChoiceReceipt) (*srd521.CreationChoiceReceipt, error) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, ErrActionRefresh
	}
	again, next, err := srd521.ResolveBardChoice(&envelope.Build, sheet, receipt.Choice)
	if err != nil || again.Reason != receipt.Reason {
		return nil, ErrActionRefresh
	}
	spells, err := json.Marshal(next.Casting.SpellCohort.Spells)
	if err != nil {
		return nil, err
	}
	discoveries, err := json.Marshal(next.Features.Discoveries)
	if err != nil {
		return nil, err
	}
	f := next.Features
	// Only these entries change, so unknown build metadata is preserved. An
	// empty Discoveries list is omitted from the saved build.
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(jsonb_set(jsonb_set(jsonb_set(jsonb_set(stats,'{srd521,casting,spell_cohort,spells}',$3::jsonb),'{srd521,features,bard_cantrip_replaced_at}',to_jsonb($4::int)),'{srd521,features,bard_spell_replaced_at}',to_jsonb($5::int)),'{srd521,features,bard_discovery_replaced_at}',to_jsonb($6::int)),'{srd521,features,discoveries}',$7::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID), spells, f.BardCantripReplacedAt, f.BardSpellReplacedAt, f.BardDiscoveryReplacedAt, discoveries); err != nil {
		return nil, err
	}
	return again, nil
}

// resolveWarlockBook writes a name on the page of the locked Warlock's Book of
// Shadows or erases one. The locked row, not the preview's sheet, decides the
// page. writer is the offered target of an entry that names nobody.
func resolveWarlockBook(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, entry string, writer uuid.UUID) (*srd521.BookPageReceipt, error) {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)).Scan(&stats); err != nil {
		return nil, err
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil || envelope.Build.Features == nil {
		return nil, ErrActionRefresh
	}
	current, err := srd521.Project(stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, ErrActionRefresh
	}
	action, character, _ := srd521.ParseBookEntry(entry)
	if character == "" {
		character = writer.String()
		entry = action + "/" + character
	} else if action == srd521.BookWrite {
		if name, err := game.BookCharacter(ctx, tx, campaignID, pc, character); err != nil {
			return nil, err
		} else if name == "" {
			return nil, ErrActionRefresh
		}
	}
	written, err := game.BookNames(ctx, tx, campaignID, []string{character})
	if err != nil {
		return nil, err
	}
	receipt, err := srd521.ApplyBookPage(&envelope.Build, current, entry)
	if err != nil {
		return nil, ErrActionRefresh
	}
	if receipt.Name = written[character] + "'s name"; character == pc.ID.String() {
		receipt.Name = "your name"
	}
	names, err := json.Marshal(envelope.Build.Features.BookNames)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=CASE WHEN $3::jsonb='null'::jsonb THEN stats#-'{srd521,features,book_names}' ELSE jsonb_set(stats,'{srd521,features,book_names}',$3::jsonb) END,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID), names); err != nil {
		return nil, err
	}
	return receipt, nil
}

// endBookAtDeath makes the Warlock's Book of Shadows disappear when it dies,
// with the names on its page. A character with no Pact of the Tome is
// untouched, and so is a book that is already gone.
func endBookAtDeath(ctx context.Context, tx pgx.Tx, campaignID, pcID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats#-'{srd521,features,book_names}','{srd521,features,book_gone}','1'),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND COALESCE((stats#>>'{srd521,features,book_gone}')::int,0)=0 AND EXISTS (SELECT 1 FROM jsonb_array_elements_text(COALESCE(stats#>'{srd521,features,invocations}','[]'::jsonb)) i WHERE i LIKE 'pact-of-the-tome:%')`, db.ToPgUUID(pcID), db.ToPgUUID(campaignID))
	return err
}
