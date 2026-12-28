package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// confirmCreationChoice saves the previewed choice on the isolated build and,
// for starting equipment, adds the package's records and its one coin record.
// The caller's transaction also records the receipt and history.
func confirmCreationChoice(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, dice srd521.Dice) (*srd521.CreationChoiceReceipt, error) {
	receipt := prepared.CreationChoice
	if receipt == nil {
		return nil, ErrActionRefresh
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	if envelope.Build.Multi() && (srd521.ClassChoiceKind(receipt.Kind) || receipt.Kind == srd521.ChooseSubclass) {
		return confirmClassChoice(ctx, tx, campaignID, pc, &envelope.Build, receipt)
	}
	if receipt.Kind == srd521.ChoosePaladinStyle {
		sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		if err != nil {
			return nil, ErrActionRefresh
		}
		again, next, err := srd521.ResolvePaladinStyle(&envelope.Build, sheet, receipt.Choice)
		if err != nil || again.Reason != receipt.Reason {
			return nil, ErrActionRefresh
		}
		// Only the style and Blessed Warrior keys change.
		changes := map[string]any{"paladin_style": next.PaladinStyle}
		if len(next.BlessedCantrips) > 0 {
			changes["blessed_cantrips"], changes["blessed_cantrip_replaced_at"] = next.BlessedCantrips, next.BlessedCantripReplacedAt
		}
		encoded, err := json.Marshal(changes)
		if err != nil {
			return nil, err
		}
		var updated []byte
		err = tx.QueryRow(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features}',(stats #> '{srd521,features}') || $3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 RETURNING stats`, pc.ID, campaignID, encoded).Scan(&updated)
		if err != nil {
			return nil, err
		}
		if _, err = srd521.Project(updated, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err != nil {
			return nil, ErrActionRefresh
		}
		return again, nil
	}
	if receipt.Kind == srd521.ChooseRangerStyle {
		sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		if err != nil {
			return nil, ErrActionRefresh
		}
		again, next, err := srd521.ResolveRangerStyle(&envelope.Build, sheet, receipt.Choice)
		if err != nil || again.Reason != receipt.Reason {
			return nil, ErrActionRefresh
		}
		encoded, err := json.Marshal(map[string]any{"fighting_style": next.FightingStyle, "druidic_warrior": next.DruidicWarrior, "cantrip_replaced_at": next.CantripReplacedAt, "spells": next.Spells})
		if err != nil {
			return nil, err
		}
		// A replaced Produce Flame takes its held flame with it.
		var updated []byte
		err = tx.QueryRow(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort}',((stats #> '{srd521,casting,spell_cohort}') - CASE WHEN $4 THEN 'flame' ELSE '' END) || $3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 RETURNING stats`, pc.ID, campaignID, encoded, next.Flame == nil).Scan(&updated)
		if err != nil {
			return nil, err
		}
		if _, err = srd521.Project(updated, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err != nil {
			return nil, ErrActionRefresh
		}
		return again, nil
	}
	if receipt.Kind == srd521.ChooseRogueExpert {
		sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		if err != nil {
			return nil, ErrActionRefresh
		}
		again, next, err := srd521.ResolveRogueExpertise(&envelope.Build, sheet, receipt.Choice)
		if err != nil || again.Reason != receipt.Reason {
			return nil, ErrActionRefresh
		}
		expertise, err := json.Marshal(next.Expertise)
		if err != nil {
			return nil, err
		}
		var updated []byte
		err = tx.QueryRow(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,expertise}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 RETURNING stats`, pc.ID, campaignID, expertise).Scan(&updated)
		if err != nil {
			return nil, err
		}
		if _, err = srd521.Project(updated, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err != nil {
			return nil, ErrActionRefresh
		}
		return again, nil
	}
	if receipt.Kind == srd521.ChooseRangerDeft {
		sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		if err != nil {
			return nil, ErrActionRefresh
		}
		again, next, err := srd521.ResolveRangerDeftChoice(&envelope.Build, sheet, receipt.Choice)
		if err != nil || again.Reason != receipt.Reason {
			return nil, ErrActionRefresh
		}
		expertise, err := json.Marshal(next.Expertise)
		if err != nil {
			return nil, err
		}
		languages, err := json.Marshal(next.Features.DeftLanguages)
		if err != nil {
			return nil, err
		}
		var updated []byte
		err = tx.QueryRow(ctx, `UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,expertise}',$3::jsonb),'{srd521,features,deft_languages}',$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 RETURNING stats`, pc.ID, campaignID, expertise, languages).Scan(&updated)
		if err != nil {
			return nil, err
		}
		if _, err = srd521.Project(updated, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err != nil {
			return nil, ErrActionRefresh
		}
		again.Choice = ""
		again.Reason = "Deft Explorer choices recorded."
		return again, nil
	}
	if receipt.Kind == srd521.ChooseWarlock {
		return confirmWarlockChoice(ctx, tx, campaignID, pc, receipt)
	}
	if receipt.Kind == srd521.ChooseRanger {
		return confirmRangerChoice(ctx, tx, campaignID, pc, receipt)
	}
	if receipt.Kind == srd521.ChooseCleric {
		return confirmClericChoice(ctx, tx, campaignID, pc, receipt)
	}
	if receipt.Kind == srd521.ChooseBard {
		return confirmBardChoice(ctx, tx, campaignID, pc, receipt)
	}
	if receipt.Kind == srd521.ChoosePaladinSpells {
		return confirmPaladinSpellChoice(ctx, tx, campaignID, pc, receipt)
	}
	if receipt.Kind == srd521.ChooseDruid {
		return confirmDruidChoice(ctx, tx, campaignID, pc, receipt)
	}
	if receipt.Kind == srd521.ChooseSorcerer {
		return confirmSorcererChoice(ctx, tx, campaignID, pc, receipt)
	}
	if receipt.Kind == srd521.SelectFeat {
		if envelope.Build.FeatSelection == nil {
			return receipt, confirmClassFeat(ctx, tx, campaignID, pc, &envelope.Build, prepared.FeatChoice, receipt.Feat)
		}
		return receipt, confirmFeatSelection(ctx, tx, campaignID, pc, envelope.Build.FeatSelection, prepared.FeatChoice, receipt.Feat)
	}
	if receipt.Kind == srd521.ChooseOrigin && envelope.Build.FeatSelection != nil {
		f := envelope.Build.FeatSelection
		if strings.HasPrefix(receipt.Choice, "human/") {
			size, err := f.SelectHuman(receipt.Choice)
			if err != nil || pc.Level != 1 {
				return nil, ErrActionRefresh
			}
			saved, err := json.Marshal(f)
			if err != nil {
				return nil, err
			}
			var updated []byte
			if err = tx.QueryRow(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,feat_selection}',$1::jsonb)||jsonb_build_object('srd521_size',$4::text),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 RETURNING stats`, saved, pc.ID, campaignID, size).Scan(&updated); err != nil {
				return nil, err
			}
			if _, err = srd521.Project(updated, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err != nil {
				return nil, ErrActionRefresh
			}
			receipt.Choice = ""
			receipt.Reason = "Origin choice recorded."
			return receipt, nil
		}
		var pack srd521.EquipmentPackage
		var err error
		delta := 0
		if c := prepared.CampaignBackground; c != nil {
			if pc.HP != pc.MaxHP || pc.Experience != 0 {
				return nil, ErrActionRefresh
			}
			pack, delta, err = envelope.Build.SelectCampaignBackground(receipt.Choice, *c)
		} else {
			pack, err = f.SelectBackground(receipt.Choice)
		}
		if err != nil || pc.Level != 1 {
			return nil, ErrActionRefresh
		}
		saved, err := json.Marshal(f)
		if err != nil {
			return nil, err
		}
		var updated []byte
		if prepared.CampaignBackground != nil {
			scores, marshalErr := json.Marshal(envelope.Build.Abilities)
			if marshalErr != nil {
				return nil, marshalErr
			}
			err = tx.QueryRow(ctx, `UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,feat_selection}',$1::jsonb),'{srd521,abilities}',$4::jsonb),hp=hp+$5,max_hp=max_hp+$5,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 RETURNING stats`, saved, pc.ID, campaignID, scores, delta).Scan(&updated)
			pc.HP += delta
			pc.MaxHP += delta
		} else {
			err = tx.QueryRow(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,feat_selection}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 RETURNING stats`, saved, pc.ID, campaignID).Scan(&updated)
		}
		if err != nil {
			return nil, err
		}
		if _, err = srd521.Project(updated, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err != nil {
			return nil, ErrActionRefresh
		}
		if err = grantCreationEquipment(ctx, tx, campaignID, pc, pack.Items, pack.Gold); err != nil {
			return nil, err
		}
		receipt.Choice = ""
		receipt.Reason = "Background recorded."
		return receipt, nil
	}
	if receipt.Kind == srd521.ChooseOrigin && envelope.Build.CreationChoices == nil {
		saved, delta, err := srd521.AdvanceStartingScores(pc.Stats, receipt.Choice, dice)
		maximum := pc.MaxHP + delta
		if err != nil || pc.Level != 1 || pc.Experience != 0 || pc.HP != pc.MaxHP {
			return nil, ErrActionRefresh
		}
		if _, err = srd521.Project(saved, 1, maximum, maximum, 0); err != nil {
			return nil, ErrActionRefresh
		}
		_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=$1::jsonb,hp=$2,max_hp=$2,updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, saved, maximum, pc.ID, campaignID)
		receipt.Choice = ""
		receipt.Reason = "Starting score choice recorded."
		return receipt, err
	}
	// On the playable Monk fixture, keep the advanced level, HP roll and
	// spent Focus. Only the separately confirmed subclass changes.
	if f := envelope.Build.Monk; f != nil && receipt.Kind == srd521.ChooseSubclass {
		if pc.Level != 3 || f.Subclass != "" || receipt.Choice != srd521.OpenHand {
			return nil, ErrActionRefresh
		}
		_, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,subclass}',to_jsonb($1::text)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, receipt.Choice, pc.ID, campaignID)
		return receipt, err
	}
	// The class feature Paladin keeps its level and spent uses; only the oath
	// it swears changes.
	if f := envelope.Build.Features; f != nil && envelope.Build.Class == "paladin" && receipt.Kind == srd521.ChooseSubclass {
		if f.Subclass != "" || receipt.Choice != srd521.OathOfDevotion {
			return nil, ErrActionRefresh
		}
		var updated []byte
		if err := tx.QueryRow(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,subclass}',to_jsonb($1::text)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 RETURNING stats`, receipt.Choice, pc.ID, campaignID).Scan(&updated); err != nil {
			return nil, err
		}
		if _, err := srd521.Project(updated, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err != nil {
			return nil, ErrActionRefresh
		}
		return receipt, nil
	}
	fixture := envelope.Build.CreationChoices
	if fixture == nil {
		return nil, ErrActionRefresh
	}
	// Confirm the equipment and convert the staged admission in one transaction.
	// Keep the original choices alongside the active feature record.
	if fixture.Admitted() && receipt.Kind == srd521.ChooseStartingEquipment {
		tool := ""
		if receipt.Choice == srd521.EquipmentPackageA && fixture.BardAdmission != nil {
			tool = fixture.BardAdmission.Instrument
		} else if receipt.Choice == srd521.EquipmentPackageA && fixture.MonkAdmission != nil {
			tool = fixture.MonkAdmission.Origin.Tool
		}
		pack, ok := srd521.StartingEquipmentFor(receipt.Class, receipt.Choice, tool)
		if !ok || receipt.Class != envelope.Build.Class || pc.Level != 1 || pc.Experience != 0 || pc.HP != pc.MaxHP {
			return nil, ErrActionRefresh
		}
		record := struct {
			Origin      *srd521.OriginRecord `json:"origin"`
			Class       srd521.ClassOrigin   `json:"class"`
			Style       string               `json:"style,omitempty"`
			Masteries   []string             `json:"masteries"`
			Skills      []string             `json:"skills,omitempty"`
			Instruments []string             `json:"instruments,omitempty"`
			Instrument  string               `json:"instrument,omitempty"`
			Spells      []string             `json:"spells,omitempty"`
			Cantrips    []string             `json:"cantrips,omitempty"`
			Book        []string             `json:"book,omitempty"`
			Prepared    []string             `json:"prepared,omitempty"`
			Invocation  string               `json:"invocation,omitempty"`
			Expertise   []string             `json:"expertise,omitempty"`
			Language    string               `json:"language,omitempty"`
		}{Origin: fixture.Origin}
		var features *srd521.FeatureFixture
		var casting *srd521.CastingBuild
		var monk *srd521.MonkFixture
		var expertise []string
		var err error
		if a := fixture.FighterAdmission; a != nil {
			features, err = fixture.FighterFeatureFixture(&envelope.Build, pc.Level)
			record.Class, record.Style, record.Masteries = a.Origin, a.Style, a.Masteries
			receipt.Reason = "Fighter level 1 confirmed with a d10 Hit Die, " + a.Style + ", Second Wind and Weapon Mastery. " + receipt.Name + "."
		} else if a := fixture.BarbarianAdmission; a != nil {
			features, err = fixture.BarbarianFeatureFixture(&envelope.Build, pc.Level)
			record.Class, record.Masteries = a.Origin, a.Masteries
			receipt.Reason = "Barbarian level 1 confirmed with a d12 Hit Die, Rage, Unarmored Defense and Weapon Mastery. " + receipt.Name + "."
		} else if a := fixture.SorcererAdmission; a != nil {
			features, casting, err = fixture.SorcererFeatureFixture(&envelope.Build, pc.Level)
			record.Class, record.Spells = a.Origin, a.Spells
			receipt.Reason = "Sorcerer level 1 confirmed with a d6 Hit Die, Innate Sorcery and Spellcasting. " + receipt.Name + "."
		} else if a := fixture.RangerAdmission; a != nil {
			features, casting, err = fixture.RangerFeatureFixture(&envelope.Build, pc.Level)
			record.Class, record.Spells, record.Masteries = a.Origin, a.Spells, a.Masteries
			receipt.Reason = "Ranger level 1 confirmed with a d10 Hit Die, Wisdom Spellcasting, Favored Enemy and Weapon Mastery. " + receipt.Name + "."
		} else if a := fixture.WarlockAdmission; a != nil {
			features, casting, err = fixture.WarlockFeatureFixture(&envelope.Build, pc.Level)
			record.Class, record.Cantrips, record.Prepared, record.Invocation = a.Origin, a.Cantrips, a.Prepared, a.Invocation
			pack = srd521.WarlockExpandedStartingEquipment(pack)
			if pack.ID == "" {
				return nil, ErrActionRefresh
			}
			if receipt.Choice == srd521.EquipmentPackageA {
				receipt.SourceIDs = append(receipt.SourceIDs, srd521.WarlockScholarsPackSource)
			}
			receipt.Reason = "Warlock level 1 confirmed with a d8 Hit Die, Charisma Pact Magic and " + a.Invocation + ". " + receipt.Name + "."
		} else if a := fixture.DruidAdmission; a != nil {
			features, casting, err = fixture.DruidFeatureFixture(&envelope.Build, pc.Level)
			record.Class, record.Spells = a.Origin, a.Spells
			receipt.Reason = "Druid level 1 confirmed with a d8 Hit Die, Wisdom Spellcasting, Druidic and " + a.Origin.Order + ". " + receipt.Name + "."
		} else if a := fixture.WizardAdmission; a != nil {
			features, casting, err = fixture.WizardFeatureFixture(&envelope.Build, pc.Level)
			record.Class, record.Cantrips, record.Book, record.Prepared = a.Origin, a.Cantrips, a.Book, a.Prepared
			receipt.Reason = "Wizard level 1 confirmed with a d6 Hit Die, Intelligence Spellcasting, Ritual Adept and Arcane Recovery. " + receipt.Name + "."
		} else if a := fixture.ClericAdmission; a != nil {
			features, casting, err = fixture.ClericFeatureFixture(&envelope.Build, pc.Level)
			record.Class, record.Spells = a.Origin, a.Spells
			receipt.Reason = "Cleric level 1 confirmed with a d8 Hit Die, Wisdom Spellcasting and " + a.Origin.Order + ". " + receipt.Name + "."
		} else if a := fixture.PaladinAdmission; a != nil {
			features, casting, err = fixture.PaladinFeatureFixture(&envelope.Build, pc.Level)
			record.Class, record.Spells, record.Masteries = a.Origin, a.Spells, a.Masteries
			receipt.Reason = "Paladin level 1 confirmed with a d10 Hit Die, Lay On Hands, Charisma Spellcasting and Weapon Mastery. " + receipt.Name + "."
		} else if a := fixture.RogueAdmission; a != nil {
			features, expertise, err = fixture.RogueFeatureFixture(&envelope.Build, pc.Level)
			record.Class, record.Expertise, record.Language, record.Masteries = a.Origin, a.Expertise, a.Language, a.Masteries
			receipt.Reason = "Rogue level 1 confirmed with a d8 Hit Die, Expertise, Sneak Attack, Thieves' Cant and Weapon Mastery. " + receipt.Name + "."
		} else if a := fixture.MonkAdmission; a != nil {
			monk, err = fixture.MonkFeatureFixture(&envelope.Build, pc.Level)
			record.Class = a.Origin
			receipt.Reason = "Monk level 1 confirmed with a d8 Hit Die, Martial Arts and Unarmored Defense. " + receipt.Name + "."
		} else {
			a := fixture.BardAdmission
			features, casting, err = fixture.BardFeatureFixture(&envelope.Build, pc.Level)
			record.Class = a.Origin
			record.Instruments, record.Instrument, record.Spells = a.Instruments, a.Instrument, a.Spells
			receipt.Reason = "Bard level 1 confirmed with a d8 Hit Die, Bardic Inspiration and Spellcasting. " + receipt.Name + "."
		}
		if err != nil {
			return nil, ErrActionRefresh
		}
		changes := map[string]any{}
		if monk != nil {
			monk.GrantBackgroundFeat(record.Class.Background)
			changes["monk"] = monk
		} else {
			features.GrantBackgroundFeat(record.Class.Background)
			changes["features"] = features
		}
		if casting == nil {
			casting = srd521.SpeciesCasting(&envelope.Build, receipt.Class)
		}
		if casting != nil {
			changes["casting"] = casting
		}
		if len(expertise) > 0 {
			changes["expertise"] = expertise
		}
		encoded, err := json.Marshal(changes)
		if err != nil {
			return nil, err
		}
		admission, err := json.Marshal(record)
		if err != nil {
			return nil, err
		}
		var updated []byte
		if err = tx.QueryRow(ctx, `UPDATE player_characters SET stats=jsonb_set(
			jsonb_set(stats,'{srd521}',((stats->'srd521') - 'creation_choices') || $1::jsonb),
			ARRAY[$5::text],$2::jsonb),updated_at=clock_timestamp()
			WHERE id=$3 AND campaign_id=$4 RETURNING stats`, encoded, admission, pc.ID, campaignID, "srd521_"+receipt.Class+"_admission").Scan(&updated); err != nil {
			return nil, err
		}
		// A Fighter's kinds are in its features; the others' are read here.
		if len(record.Masteries) > 0 && fixture.FighterAdmission == nil {
			if updated, err = saveAdmissionMastery(ctx, tx, campaignID, pc.ID, record.Masteries); err != nil {
				return nil, err
			}
		}
		if _, err = srd521.Project(updated, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err != nil {
			return nil, ErrActionRefresh
		}
		receipt.Items, receipt.GoldPieces = pack.Items, pack.Gold
		return receipt, grantCreationEquipment(ctx, tx, campaignID, pc, pack.Items, pack.Gold)
	}
	assigning := fixture.Origin != nil && len(fixture.Origin.Adjustment) == 0
	if receipt.Kind == srd521.ChooseOrigin {
		if fixture.Origin == nil || fixture.Origin.Confirm(receipt.Choice, dice, prepared.AlignmentApproved) != nil {
			return nil, ErrActionRefresh
		}
		receipt.Choice = ""
		receipt.Reason = "Origin choice recorded."
	} else {
		receipt.Apply(fixture)
	}
	saved, err := json.Marshal(fixture)
	if err != nil {
		return nil, err
	}
	if assigning && len(fixture.Origin.Adjustment) > 0 {
		scores, err := fixture.Origin.FinalScores()
		if err != nil || pc.HP != pc.MaxHP {
			return nil, ErrActionRefresh
		}
		abilities, err := json.Marshal(scores)
		if err != nil {
			return nil, err
		}
		// The isolated level-one Barbarian starts at full HP. Apply the
		// Constitution delta once, in the same write as the source record.
		maximum := pc.MaxHP + scores["constitution"]/2 - envelope.Build.Abilities["constitution"]/2
		_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,creation_choices}',$1::jsonb),'{srd521,abilities}',$2::jsonb),hp=$3,max_hp=$3,updated_at=clock_timestamp() WHERE id=$4 AND campaign_id=$5`, saved, abilities, maximum, pc.ID, campaignID)
		return receipt, err
	}
	if receipt.Kind == srd521.ChooseSubclass && fixture.DraconicHP {
		if pc.Level != 3 || envelope.Build.Class != "sorcerer" {
			return nil, ErrActionRefresh
		}
		// Keep current HP unchanged. The receipt and the subclass commit together.
		err := guarded(ctx, tx, `UPDATE player_characters SET
            stats=jsonb_set(stats,'{srd521,creation_choices}',(stats#>'{srd521,creation_choices}')||$1::jsonb),
            max_hp=max_hp+3,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, saved, pc.ID, campaignID)
		return receipt, err
	}
	// Only the choice entry changes, so unknown build metadata is preserved.
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,creation_choices}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, saved, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)); err != nil {
		return nil, err
	}
	if receipt.Kind != srd521.ChooseStartingEquipment {
		return receipt, nil
	}
	return receipt, grantCreationEquipment(ctx, tx, campaignID, pc, receipt.Items, receipt.GoldPieces)
}

func grantCreationEquipment(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, items []srd521.EquipmentGrant, gold int) error {
	records := append([]srd521.EquipmentGrant(nil), items...)
	records = append(records, srd521.EquipmentGrant{Name: fmt.Sprintf("Coin Pouch (%d GP)", gold), ItemType: "misc", Quantity: 1})
	for i, record := range records {
		properties := map[string]any{"srd521_id": record.ID}
		if record.ID == srd521.SpellbookID {
			properties[srd521.WizardOwnerKey] = pc.ID.String()
		}
		if i == len(items) {
			properties = map[string]any{"srd521_gold": gold}
		}
		encoded, err := json.Marshal(properties)
		if err != nil {
			return err
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties,equipped,quantity) VALUES($1,$2,$3,$4,'common',$5,false,$6) RETURNING id`, db.ToPgUUID(campaignID), db.ToPgUUID(pc.ID), record.Name, record.ItemType, encoded, record.Quantity).Scan(&id); err != nil {
			return fmt.Errorf("add starting equipment %s: %w", record.Name, err)
		}
		if record.ID == srd521.SpellbookID {
			// This item is the spellbook the character's spells are written in.
			if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,spellbook,item}',to_jsonb($1::text)) WHERE id=$2 AND campaign_id=$3 AND stats#>'{srd521,features,spellbook}' IS NOT NULL`, id.String(), db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)); err != nil {
				return fmt.Errorf("bind the spellbook: %w", err)
			}
		}
	}
	return nil
}

// CreationChoices lists the acting character's open starting equipment or
// subclass options for the TUI.
func (e *Engine) CreationChoices(ctx context.Context, campaignID uuid.UUID) ([]srd521.CreationChoice, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	_, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	return e.openCreationChoices(ctx, campaignID, pc)
}

// ClassActions lists what the acting character's class features give, for the
// terminal's /feature.
func (e *Engine) ClassActions(ctx context.Context, campaignID uuid.UUID) ([]srd521.ClassAction, error) {
	sheet, err := e.actingSheet(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	return sheet.ClassActions, nil
}

// GearActions lists what the acting character can do with its gear, for the terminal's /gear.
func (e *Engine) GearActions(ctx context.Context, campaignID uuid.UUID) ([]srd521.ClassAction, error) {
	sheet, err := e.actingSheet(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	return sheet.GearActions, nil
}

func (e *Engine) actingSheet(ctx context.Context, campaignID uuid.UUID) (*srd521.CharacterSheet, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	_, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	row, err := statedb.New(e.baseDB).GetPlayerCharacterByID(ctx, db.ToPgUUID(pc.ID))
	if err != nil {
		return nil, err
	}
	return game.ProjectCharacterSheet(ctx, e.baseDB, row)
}

// PreviewCreationChoice previews the open option an entry ID names. It returns
// a nil preview when the character has no such open option.
func (e *Engine) PreviewCreationChoice(ctx context.Context, campaignID uuid.UUID, entry string) (*game.ActionPreview, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	campaign, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	for prefix, kind := range map[string]string{"paladin-style/": srd521.ChoosePaladinStyle, "ranger-style/": srd521.ChooseRangerStyle} {
		if !strings.HasPrefix(entry, prefix) {
			continue
		}
		prepared, err := game.PrepareStoredAction(ctx, e.baseDB, campaign, pc, game.ActionIntent{ActorID: pc.ID, Kind: kind, EntryID: entry}, false)
		if err != nil {
			return nil, err
		}
		return prepared.Preview, nil
	}
	if strings.HasPrefix(entry, "deft-explorer/") {
		prepared, err := game.PrepareStoredAction(ctx, e.baseDB, campaign, pc, game.ActionIntent{ActorID: pc.ID, Kind: srd521.ChooseRangerDeft, EntryID: entry}, false)
		if err != nil {
			return nil, err
		}
		return prepared.Preview, nil
	}
	// Only this named action family uses the choice confirmation UI. The
	// regular book preview checks ownership, permission, and page state.
	if bookEntry, ok := strings.CutPrefix(entry, "protectors/"); ok {
		prepared, err := game.PrepareStoredAction(ctx, e.baseDB, campaign, pc, game.ActionIntent{ActorID: pc.ID, Kind: srd521.WarlockBookAction, EntryID: bookEntry}, false)
		if err != nil {
			return nil, err
		}
		return prepared.Preview, nil
	}
	choices, err := e.openCreationChoices(ctx, campaignID, pc)
	if err != nil {
		return nil, err
	}
	for _, choice := range choices {
		if choice.EntryID == entry {
			prepared, err := game.PrepareStoredAction(ctx, e.baseDB, campaign, pc, game.ActionIntent{ActorID: pc.ID, Kind: choice.Kind, EntryID: choice.EntryID}, false)
			if err != nil {
				return nil, err
			}
			return prepared.Preview, nil
		}
	}
	// A multi-part feat entry and a Warlock choice are composed by the
	// player, so they are validated whole instead of matched against a menu.
	if srd521.ComposedFeatEntry(entry) || srd521.ComposedWarlockEntry(entry) || srd521.ComposedClericEntry(entry) || srd521.ComposedBardEntry(entry) || srd521.ComposedDruidEntry(entry) || srd521.ComposedSorcererEntry(entry) || srd521.ComposedPaladinEntry(entry) || srd521.ComposedRangerEntry(entry) {
		kind := srd521.SelectFeat
		if srd521.ComposedWarlockEntry(entry) {
			kind = srd521.ChooseWarlock
		}
		if srd521.ComposedClericEntry(entry) {
			kind = srd521.ChooseCleric
		}
		if srd521.ComposedBardEntry(entry) {
			kind = srd521.ChooseBard
		}
		if srd521.ComposedDruidEntry(entry) {
			kind = srd521.ChooseDruid
		}
		if srd521.ComposedSorcererEntry(entry) {
			kind = srd521.ChooseSorcerer
		}
		if srd521.ComposedPaladinEntry(entry) {
			kind = srd521.ChoosePaladinSpells
		}
		if srd521.ComposedRangerEntry(entry) {
			kind = srd521.ChooseRanger
		}
		prepared, err := game.PrepareStoredAction(ctx, e.baseDB, campaign, pc, game.ActionIntent{ActorID: pc.ID, Kind: kind, EntryID: entry}, false)
		if err != nil {
			return nil, err
		}
		return prepared.Preview, nil
	}
	return nil, nil
}

// openCreationChoices reads the options from the projected sheet; a build with
// no sheet has none.
func (e *Engine) openCreationChoices(ctx context.Context, campaignID uuid.UUID, pc domain.PlayerCharacter) ([]srd521.CreationChoice, error) {
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, nil
	}
	if pc.Level == 1 && pc.HP == pc.MaxHP && pc.Experience == 0 {
		if _, err := game.CampaignBackgroundChoices(ctx, e.baseDB, campaignID, pc.Stats, sheet, ""); err != nil {
			return nil, err
		}
	}
	now, err := game.ReadSpellClock(ctx, e.baseDB, campaignID)
	if err != nil {
		return nil, err
	}
	if err := game.ApplySpeciesActions(ctx, e.baseDB, campaignID, pc, sheet, now); err != nil {
		return nil, err
	}
	return append(sheet.CreationChoices, sheet.SpeciesActions...), nil
}

// confirmFeatSelection saves the feat with its grant and the maximum Hit
// Points its Constitution increase gives every level. Current HP is unchanged.
func confirmFeatSelection(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, fixture *srd521.FeatSelectionFixture, chosen *srd521.SelectedFeat, selection *srd521.FeatSelection) error {
	if fixture == nil || chosen == nil || selection == nil || selection.MaxHPBefore != pc.MaxHP {
		return ErrActionRefresh
	}
	if chosen.Grant == srd521.InitiateReplaceGrant {
		// A Magic Initiate spell change saves in place of its selection.
		if !srd521.ApplyInitiateReplacement(fixture, *chosen) {
			return ErrActionRefresh
		}
	} else {
		fixture.Feats = append(fixture.Feats, *chosen)
	}
	saved, err := json.Marshal(fixture)
	if err != nil {
		return err
	}
	// Only the feat entry and maximum HP change, so unknown build metadata is
	// preserved.
	_, err = tx.Exec(ctx, `UPDATE player_characters SET max_hp=$1,stats=jsonb_set(stats,'{srd521,feat_selection}',$2::jsonb),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, selection.MaxHPAfter, saved, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID))
	return err
}

// confirmClassFeat saves a feat, or a changed Magic Initiate spell, on the
// class record, with the score increases
// and skills it gives and the maximum Hit Points of a Constitution increase.
// Current HP is unchanged.
func confirmClassFeat(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, b *srd521.Build, chosen *srd521.SelectedFeat, selection *srd521.FeatSelection) error {
	if chosen == nil || selection == nil || selection.MaxHPBefore != pc.MaxHP || srd521.SaveClassFeat(b, *chosen) != nil {
		return ErrActionRefresh
	}
	record, feats := "features", []srd521.SelectedFeat(nil)
	if b.Monk != nil && !b.Multi() {
		record, feats = "monk", b.Monk.Feats
	} else {
		feats = b.Features.Feats
	}
	saved, err := json.Marshal(feats)
	if err != nil {
		return err
	}
	abilities, err := json.Marshal(b.Abilities)
	if err != nil {
		return err
	}
	skills, err := json.Marshal(b.Skills)
	if err != nil {
		return err
	}
	// Magic Initiate gives a class without Spellcasting its casting entry.
	casting := []byte("{}")
	if b.Casting != nil {
		if casting, err = json.Marshal(map[string]any{"casting": b.Casting}); err != nil {
			return err
		}
	}
	var updated []byte
	if err := tx.QueryRow(ctx, `UPDATE player_characters SET max_hp=$1,stats=jsonb_set(jsonb_set(jsonb_set(jsonb_set(stats,'{srd521}',(stats->'srd521')||$8::jsonb),ARRAY['srd521',$2::text,'feats'],$3::jsonb),'{srd521,abilities}',$4::jsonb),'{srd521,skills}',$5::jsonb),updated_at=clock_timestamp() WHERE id=$6 AND campaign_id=$7 RETURNING stats`,
		selection.MaxHPAfter, record, saved, abilities, skills, pc.ID, campaignID, casting).Scan(&updated); err != nil {
		return err
	}
	if _, err := srd521.Project(updated, pc.Level, pc.HP, selection.MaxHPAfter, pc.Experience); err != nil {
		return ErrActionRefresh
	}
	return nil
}

// OriginResults is for the trusted TUI, using the same actor as /choices.
func (e *Engine) OriginResults(ctx context.Context, campaignID uuid.UUID) ([]string, error) {
	campaign, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	_, err = srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if campaign.Status != domain.CampaignStatusActive || campaign.RulesVersion != domain.RulesVersionSRD521 || err != nil || pc.Status != "active" {
		return nil, nil
	}
	records := srd521.PrivateOriginResults(pc.Stats)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &envelope) == nil {
		sheet, e := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		if e == nil {
			if options := srd521.DeftChoiceOptions(envelope.Build, sheet); len(options) > 0 {
				records = append(records, "Deft Explorer: /choose deft-explorer/SKILL/LANGUAGE/LANGUAGE (omit skill/ prefix); options: "+strings.Join(options, ", "))
			}
		}
	}
	return records, nil
}

// confirmPaladinSpellChoice saves a Paladin spell choice the locked row still
// allows: only the prepared spells and the replacement record are written.
func confirmPaladinSpellChoice(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, receipt *srd521.CreationChoiceReceipt) (*srd521.CreationChoiceReceipt, error) {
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
	again, next, err := srd521.ResolvePaladinSpellChoice(&envelope.Build, sheet, receipt.Choice)
	if err != nil || again.Reason != receipt.Reason {
		return nil, ErrActionRefresh
	}
	spells, err := json.Marshal(next.Casting.SpellCohort.Spells)
	if err != nil {
		return nil, err
	}
	features := map[string]any{}
	if next.Features.PaladinPreparedRest != nil {
		features["paladin_prepared_rest"] = *next.Features.PaladinPreparedRest
	}
	changes, err := json.Marshal(features)
	if err != nil {
		return nil, err
	}
	var updated []byte
	if err := tx.QueryRow(ctx, `UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,casting,spell_cohort,spells}',$3::jsonb),'{srd521,features}',(stats #> '{srd521,features}') || $4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 RETURNING stats`, pc.ID, campaignID, spells, changes).Scan(&updated); err != nil {
		return nil, err
	}
	if _, err := srd521.Project(updated, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err != nil {
		return nil, ErrActionRefresh
	}
	return again, nil
}
