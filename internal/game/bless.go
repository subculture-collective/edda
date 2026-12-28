package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// blessRecipientProfile is the reserved trusted ruling that makes another
// creature a Bless recipient, on an NPC's properties or a character's stats.
const blessRecipientProfile = "bless-isolated-v1"

// BlessEffect is the one live Bless cast whose d4 a creature's roll adds.
type BlessEffect struct {
	ID        uuid.UUID
	CasterID  uuid.UUID
	StartedAt int
	ExpiresAt int
}

// ReadBlessEffect chooses the latest live Bless cast on recipient by persisted
// cast order: equal casts never stack, and an earlier cast applies again when a
// later one ends first. The caster's saved Concentration is the authority. A
// Potion of Heroism gives the same effect without one.
func ReadBlessEffect(ctx context.Context, database statedb.DBTX, campaign, recipient uuid.UUID, now int) (*BlessEffect, error) {
	cast, err := readBlessCast(ctx, database, campaign, recipient, now)
	if err != nil || cast != nil {
		return cast, err
	}
	potions, err := ReadPotions(ctx, database, campaign, recipient, now)
	if err != nil {
		return nil, err
	}
	for _, p := range potions {
		if p.Spell != srd521.BlessSpell {
			continue
		}
		id, err := uuid.Parse(p.ID)
		if err != nil {
			return nil, err
		}
		return &BlessEffect{ID: id, CasterID: recipient, StartedAt: p.StartedAt, ExpiresAt: p.ExpiresAt}, nil
	}
	return nil, nil
}

// readBlessCast is the latest live cast.
func readBlessCast(ctx context.Context, database statedb.DBTX, campaign, recipient uuid.UUID, now int) (*BlessEffect, error) {
	rows, err := database.Query(ctx, `SELECT c.id,c.caster_id,c.started_at,c.expires_at FROM concentration_casts c JOIN concentration_recipients r ON r.cast_id=c.id JOIN player_characters p ON p.id=c.caster_id AND p.campaign_id=c.campaign_id WHERE c.campaign_id=$1 AND r.recipient_id=$2 AND c.spell='bless' AND c.started_at<=$3 AND c.expires_at>$3 AND p.hp>0 AND p.status='active' AND p.stats#>>'{srd521,casting,concentration,id}'=c.id::text AND p.stats#>>'{srd521,casting,concentration,spell}'='bless'`+outsideAntimagic("$2")+` ORDER BY c.cast_order DESC LIMIT 1`, campaign, recipient, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	var e BlessEffect
	if err := rows.Scan(&e.ID, &e.CasterID, &e.StartedAt, &e.ExpiresAt); err != nil {
		return nil, err
	}
	return &e, rows.Err()
}

// BlessCastID is ReadBlessEffect as the roll resolvers take it: the live cast
// ID, or empty without one.
func BlessCastID(ctx context.Context, database statedb.DBTX, campaign, recipient uuid.UUID, now int) (string, error) {
	e, err := ReadBlessEffect(ctx, database, campaign, recipient, now)
	if err != nil || e == nil {
		return "", err
	}
	return e.ID.String(), nil
}

// applyBlessNote tells a preview that the actor's Bless changes the rolls it
// confirms, and fingerprints that cast so a changed effect needs a new preview.
// It never rolls the d4.
func applyBlessNote(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, preview *ActionPreview) error {
	var rolls string
	switch preview.Intent.Kind {
	case srd521.SavingThrow, srd521.SaveDamageResolve:
		rolls = "this saving throw"
	case srd521.DeathSave:
		rolls = "this Death Saving Throw"
	case srd521.SpellCast:
		if preview.Intent.EntryID != srd521.AcidArrowSpell {
			return nil
		}
		rolls = "this spell attack roll"
	case srd521.CounterspellReact:
		rolls = "this Constitution saving throw"
	case srd521.MartialAttack, combat.EncounterReact:
		rolls = "this attack roll"
	case combat.EncounterEndTurn:
		rolls = "your saving throws before your next turn"
	default:
		return nil
	}
	now, err := ReadSpellClock(ctx, database, campaign)
	if err != nil {
		return err
	}
	e, err := ReadBlessEffect(ctx, database, campaign, actor, now)
	if err != nil || e == nil {
		return err
	}
	preview.Options = append(preview.Options, "Bless: add 1d4 to "+rolls+" while the effect lasts.")
	preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/spells/bless")
	preview.ExpectedRevision = fmt.Sprintf("blessed-v1:%x", sha256.Sum256([]byte(preview.ExpectedRevision+e.ID.String())))
	return nil
}

// pricedHolySymbol is the owned Material component Bless requires.
type pricedHolySymbol struct {
	ID        uuid.UUID
	Value     int
	UpdatedAt time.Time
}

// attunedTalisman is true for a magic item that serves whoever is attuned to it as a Holy
// Symbol; slugs is the parameter that holds srd521.HolyTalismans.
func attunedTalisman(slugs string) string {
	return `properties->>'srd521_attuned'='true' AND split_part(split_part(properties->>'srd521_item','/items/',2),'/',1)=ANY(` + slugs + `::text[])`
}

// readHolySymbol returns an owned Holy Symbol worth at least 5 GP. An item
// record with no value of its own has the listed price, which is 5 GP for every
// form of Holy Symbol. A name, a description or a Spellcasting Focus ruling is
// not a Holy Symbol.
func readHolySymbol(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, lock bool) (*pricedHolySymbol, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,properties,updated_at FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND (properties->>'srd521_id'=ANY($3::text[]) OR starts_with(properties->>'srd521_item',$4) OR `+attunedTalisman("$5")+`) ORDER BY id`+locking, campaign, actor, []string{srd521.HolySymbolID, srd521.EquipmentIdentityForSlug(srd521.HolySymbolID)}, srd521.HolySymbolForms, srd521.HolyTalismans)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found *pricedHolySymbol
	for rows.Next() {
		var symbol pricedHolySymbol
		var raw []byte
		if err := rows.Scan(&symbol.ID, &raw, &symbol.UpdatedAt); err != nil {
			return nil, err
		}
		var properties struct {
			Value json.RawMessage `json:"value_gp"`
		}
		if json.Unmarshal(raw, &properties) != nil {
			continue
		}
		if properties.Value == nil {
			properties.Value = json.RawMessage(strconv.Itoa(srd521.HolySymbolMinGP))
		}
		if found == nil && json.Unmarshal(properties.Value, &symbol.Value) == nil && symbol.Value >= srd521.HolySymbolMinGP {
			found = &symbol
		}
	}
	return found, rows.Err()
}

// readBlessRecipients lists the other creatures this caster may bless: the
// owner's other active characters and living, already encountered NPCs, each in
// the caster's scene with its own trusted ruling or named in the caster's
// company. Others are never listed.
func readBlessRecipients(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, lock bool) ([]HealingTarget, error) {
	if pc.CurrentLocationID == nil {
		return nil, nil
	}
	characters, creatures := "", ""
	if lock {
		characters, creatures = " FOR UPDATE OF p", " FOR UPDATE OF n"
	}
	result := []HealingTarget{}
	for _, query := range []struct {
		sql  string
		args []any
	}{
		{`SELECT p.id,p.name,p.hp,p.updated_at,p.stats->'srd521_bless' FROM player_characters p WHERE p.campaign_id=$1 AND p.current_location_id=$2 AND p.id<>$3 AND p.user_id=$4 AND p.status='active' AND p.hp>0 AND p.stats ? 'srd521_bless' ORDER BY p.id` + characters, []any{campaign.ID, *pc.CurrentLocationID, pc.ID, campaign.CreatedBy}},
		{`SELECT n.id,n.name,n.hp,n.updated_at,n.properties->'srd521_bless' FROM npcs n WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.alive AND n.hp>0 AND n.properties ? 'srd521_bless' AND EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved)) ORDER BY n.id` + creatures, []any{campaign.ID, *pc.CurrentLocationID}},
	} {
		rows, err := database.Query(ctx, query.sql, query.args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var target HealingTarget
			var raw []byte
			if err := rows.Scan(&target.ID, &target.Name, &target.HP, &target.UpdatedAt, &raw); err != nil {
				rows.Close()
				return nil, err
			}
			space, ok := recipientSpace(raw, blessRecipientProfile, pc.ID, pc.CurrentLocationID, srd521.BlessRangeFeet)
			if !ok {
				continue
			}
			target.Space = space
			result = append(result, target)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	needs := cohortNeeds{rangeFeet: srd521.BlessRangeFeet}
	party, err := readCohortCharacters(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return nil, err
	}
	company, err := readCohortCreatures(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return nil, err
	}
	for _, t := range slices.Concat(party, company) {
		if t.HP > 0 && !slices.ContainsFunc(result, func(known HealingTarget) bool { return known.ID == t.ID }) {
			result = append(result, HealingTarget{ID: t.ID, Name: t.Name, HP: t.HP, Space: combat.Space{DistanceFeet: &t.Distance, Cover: t.Cover}, UpdatedAt: t.UpdatedAt})
		}
	}
	return result, nil
}

// alliesToHelp lists the living allies within feet of the player in a fight that
// nothing hides completely.
func alliesToHelp(encounter *combat.Encounter, feet int) []HealingTarget {
	var out []HealingTarget
	for _, a := range encounter.Allies() {
		space := encounter.SpaceOf(a.ID)
		if a.HP <= 0 || encounter.Away(a.ID) || space == nil || space.Cover == "total" {
			continue
		}
		if distance := encounter.DistanceTo(a.ID); distance >= 0 && distance <= feet {
			out = append(out, HealingTarget{ID: a.ID, Name: a.Name, HP: a.HP, MaxHP: a.MaxHP, Space: combat.Space{DistanceFeet: &distance}})
		}
	}
	return out
}

// BlessRecipients validates the explicit selection against this preparation:
// one to three distinct offered creatures. It returns their names in order.
func (s *StoredAction) BlessRecipients(selected []uuid.UUID) ([]string, bool) {
	if len(selected) < 1 || len(selected) > max(s.Preview.MaxTargets, srd521.BlessMaxRecipients) {
		return nil, false
	}
	names := make([]string, 0, len(selected))
	for i, id := range selected {
		if slices.Contains(selected[:i], id) {
			return nil, false
		}
		offered := slices.IndexFunc(s.Preview.Targets, func(t ActionTarget) bool { return t.ID == id })
		if offered < 0 {
			return nil, false
		}
		name := s.SelfName
		if target := s.HealingTarget(id); target != nil {
			name = target.Name
		}
		names = append(names, name)
	}
	return names, true
}

// blessSpell is Bless as an item casts it; a caster's own Bless has records of its own.
var blessSpell = srd521.CohortSpell{ID: srd521.BlessSpell, Label: "Bless", Level: 1}

func prepareBless(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	preview, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	preview.Intent = intent
	result := &StoredAction{Preview: preview, SelfName: pc.Name}
	if !preview.Available {
		return result, nil
	}
	preview.Available, preview.Modifier = false, nil
	preview.Reason = "Choose Bless with a level 1 slot."
	fromItem := intent.ItemID != uuid.Nil
	if intent.Ability != "" || intent.Skill != "" || (intent.SlotLevel < 1 && !fromItem) || intent.SlotLevel > 9 {
		return result, nil
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || sheet.Spellcasting == nil && !fromItem {
		return result, nil
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	srd521.BindClassCasting(&envelope.Build, sheet, intent.EntryID)
	if fromItem {
		var reason string
		if result.Scroll, reason, err = readItemCast(ctx, database, campaign, pc, &envelope.Build, sheet, blessSpell, intent.ItemID, 0, lock); err != nil {
			return nil, err
		}
		if reason == "" {
			reason = result.Scroll.quickly(intent, sheet, blessSpell)
		}
		if reason == "" && intent.SlotLevel != 0 && intent.SlotLevel != result.Scroll.Casting.Level {
			reason = "The item casts Bless at its own level."
		}
		if reason != "" {
			result.Scroll, preview.Reason = nil, reason
			return result, nil
		}
		intent.SlotLevel = result.Scroll.Casting.Level
		preview.Intent = intent
	}
	class, record := srd521.ClassBlessFor(&envelope.Build, sheet)
	if fromItem {
		record = false
	} else if record != srd521.IsClassBlessEntry(intent.EntryID) || record && class.Entry != intent.EntryID || (!record && (!srd521.BlessEligible(&envelope.Build) || intent.SlotLevel != 1)) || pc.UserID != campaign.CreatedBy {
		preview.Reason = "Bless is not available to this caster."
		return result, nil
	}
	limit, slots := srd521.BlessMaxRecipients, envelope.Build.Casting.Slots
	if fromItem {
		limit = intent.SlotLevel + 2
	} else if record {
		if class.Slots[intent.SlotLevel-1] == 0 {
			preview.Reason = "You have no " + class.Class + " slot of that level."
			return result, nil
		}
		limit, slots = intent.SlotLevel+2, srd521.CastSlotsLeft(sheet, intent.SlotLevel)
	}
	symbol, err := readHolySymbol(ctx, database, campaign.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	result.HealingTargets, err = readBlessRecipients(ctx, database, campaign, pc, lock)
	if err != nil {
		return nil, err
	}
	result.HolySymbol = symbol != nil
	seen := []any{preview.ExpectedRevision, symbol, result.HealingTargets}
	if fromItem {
		seen = append(seen, result.Scroll)
	}
	encoded, err := json.Marshal(seen)
	if err != nil {
		return nil, err
	}
	preview.ExpectedRevision = fmt.Sprintf("bless-v1:%x", sha256.Sum256(encoded))
	preview.CostStatus = "fixture-only"
	if record || fromItem {
		preview.MaxTargets = limit
	}
	preview.Targets = []ActionTarget{{ID: pc.ID, Label: pc.Name + " (self)"}}
	for _, target := range result.HealingTargets {
		preview.Targets = append(preview.Targets, ActionTarget{ID: target.ID, Label: target.Name + " (known creature)", DistanceFeet: target.Space.DistanceFeet, ReachFeet: srd521.BlessRangeFeet})
	}
	preview.Options = []string{"Bless; Magic action; one level 1 slot; verbal and somatic components and your Holy Symbol worth at least 5 GP (not consumed). Choose one to three creatures within 30 feet with a clear path. Each adds 1d4 to every attack roll and saving throw while your concentration lasts, up to 60 seconds. Equal casts do not stack. Replaces your current concentration. Higher slots are unavailable."}
	preview.Costs = []ActionCost{{ResourceID: "spell-slot-1", Amount: 1}, {ResourceID: "magic-action", Amount: 1}}
	preview.SourceIDs = []string{"srd-5.2.1:content/spells/bless", "srd-5.2.1:content/rules-glossary/concentration", "srd-5.2.1:content/cleric/spellcasting"}
	if record {
		preview.Options = []string{fmt.Sprintf("Bless; one level %d %s slot and Magic action; choose one to %d known creatures within 30 feet with a clear path. Holy Symbol worth 5 GP or more, not consumed; d4 on attack rolls and saving throws while concentration lasts, up to 1 minute.", intent.SlotLevel, class.Class, limit)}
		preview.Costs = []ActionCost{{ResourceID: srd521.SlotResource(sheet, intent.SlotLevel), Amount: 1}, {ResourceID: "magic-action", Amount: 1}}
		preview.SourceIDs = []string{"srd-5.2.1:content/spells/bless", "srd-5.2.1:content/" + strings.ToLower(class.Class) + "/spellcasting", "srd-5.2.1:content/rules-glossary/concentration"}
	}
	if fromItem {
		preview.Options = []string{result.Scroll.itemNote(sheet, blessSpell), fmt.Sprintf("Bless; Magic action; choose one to %d known creatures within 30 feet with a clear path; each adds 1d4 to attack rolls and saving throws while your concentration lasts, up to 1 minute. Replaces your current concentration.", limit)}
		takes := "magic-action"
		if result.Scroll.Casting.Quick || result.Scroll.Casting.Time == srd521.CastingBonusAction {
			takes, preview.Options[1] = "bonus-action", strings.Replace(preview.Options[1], "Magic action", "Bonus Action", 1)
		}
		preview.Costs = append(result.Scroll.cost(sheet), ActionCost{ResourceID: takes, Amount: 1})
		preview.SourceIDs = []string{"srd-5.2.1:content/spells/bless", result.Scroll.Casting.Source, "srd-5.2.1:content/rules-glossary/concentration"}
	}
	if note := strainNote(pc.Stats, result.CastLevels(intent)); note != "" {
		preview.Options = append(preview.Options, note)
	}
	switch {
	case !envelope.Build.Casting.Verbal || !envelope.Build.Casting.Somatic:
		preview.Reason = "Bless requires verbal and somatic components."
	case fromItem:
		preview.Available, preview.Reason = true, ""
	case symbol == nil:
		preview.Reason = "Bless requires an owned Holy Symbol with a recorded value of at least 5 GP; a Spellcasting Focus cannot replace it."
	case slots <= 0:
		preview.Reason = fmt.Sprintf("No level %d spell slot remains.", intent.SlotLevel)
	default:
		preview.Available, preview.Reason = true, ""
	}
	return result, nil
}
