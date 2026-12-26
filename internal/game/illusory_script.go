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
	"slices"
	"strings"
	"time"
)

type ScriptTarget struct {
	ID            uuid.UUID
	Holder        uuid.UUID
	HolderUpdated time.Time
	ItemUpdated   time.Time
	Name          string
	Raw           []byte
	Mark          *srd521.ScriptMark
}
type ScriptPlan struct {
	Declaration *srd521.ScriptDeclaration
	Ink         *CohortMaterial
	Targets     []ScriptTarget
}

func ReadScriptTarget(ctx context.Context, db statedb.DBTX, campaign, item, location uuid.UUID, lock bool) (*ScriptTarget, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF i"
	}
	t := &ScriptTarget{ID: item}
	err := db.QueryRow(ctx, `SELECT i.name,i.properties,p.id,p.updated_at,i.updated_at FROM items i JOIN player_characters p ON p.id=i.player_character_id AND p.campaign_id=i.campaign_id WHERE i.id=$1 AND i.campaign_id=$2 AND i.quantity=1 AND p.current_location_id=$3`+suffix, item, campaign, location).Scan(&t.Name, &t.Raw, &t.Holder, &t.HolderUpdated, &t.ItemUpdated)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t.Mark, err = srd521.DecodeScriptMark(t.Raw)
	if err != nil || t.Mark == nil || t.Mark.Script.Material != item {
		return nil, nil
	}
	return t, nil
}
func ProjectScriptRead(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, reader domain.PlayerCharacter, sheet *srd521.CharacterSheet, now int) error {
	conditions, err := srd521.DecodeConditions(reader.Stats)
	if err != nil || conditions.IsUnconscious() || conditions.Has(srd521.ConditionBlinded) {
		return nil
	}

	if reader.CurrentLocationID == nil {
		return nil
	}
	var access srd521.ScriptReadAccess
	if !readContact(reader.Stats, srd521.ScriptReadKey, &access) || !access.Ruling.Valid(*reader.CurrentLocationID) || !*access.Ruling.Readable {
		return nil
	}
	r := access.Ruling
	if r.Distance != nil && access.Reader != reader.ID {
		return nil
	}
	t, err := ReadScriptTarget(ctx, db, campaign.ID, r.Item, r.Location, false)
	if err != nil || t == nil {
		return err
	}
	if t.Holder != access.Holder || t.Mark.CastID != access.CastID || t.Mark.Started > now || r.Distance != nil && !currentScriptMeasurement(access, reader, t) {
		return nil
	}
	// Actual True Seeing source effects, not arbitrary sight declarations, can
	// reveal the original only under the independently measured read authorization.
	trueSight := false
	if r.ClearReadWithin(120) && t.Mark.Live(now) {
		level, err := scriptMarkSourceLevel(ctx, db, campaign.ID, t)
		if err != nil {
			return err
		}
		if level == 0 {
			return nil
		}
		enc, err := ReadEncounter(ctx, db, campaign.ID)
		if err != nil {
			return err
		}
		if enc != nil && enc.Status == "active" {
			return nil
		} // measured scene facts are not live encounter positioning
		effects, err := srd521.DecodeRangerEffects(reader.Stats)
		if err != nil {
			return err
		}
		for _, e := range effects {
			if e.Spell == srd521.TrueSeeingSpell && e.StartedAt <= now && now < e.ExpiresAt && *r.Distance <= e.Potency {
				cast, err := uuid.Parse(e.CastID)
				if err != nil {
					continue
				}
				caster, err := uuid.Parse(e.CasterID)
				if err != nil {
					continue
				}
				req, receipt, err := scriptSourceReceipt(ctx, db, campaign.ID, cast)
				if err != nil {
					return err
				}
				if req == nil {
					continue
				}
				printed, _, ok := srd521.ParseCohortEntry(req.Intent.EntryID)
				if ok && printed.ID == srd521.TrueSeeingSpell && req.Intent.ActorID == caster && req.Intent.SlotLevel == receipt.SlotLevel && receipt.Spell == srd521.TrueSeeingSpell && receipt.TimeAfter == e.StartedAt && receipt.SlotLevel >= 6 && slices.ContainsFunc(receipt.Results, func(x srd521.CohortResult) bool { return x.TargetID == reader.ID.String() }) {
					trueSight = true
					break
				}
			}
		}
	}
	view := t.Mark.ViewWithTruesight(reader.ID, now, trueSight)
	label := fmt.Sprintf("Illusory Script reading (%s): %s", t.Name, view.Text)
	if view.Handwriting != "" {
		label += fmt.Sprintf(" [%s; language: %s]", view.Handwriting, view.Language)
	}
	sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: "illusory-script-read:" + r.Item.String(), Label: label, SourceID: srd521.ScriptSource, Playable: false})
	return nil
}
func validateScriptReaders(ctx context.Context, db statedb.DBTX, campaign, owner uuid.UUID, readers []uuid.UUID, lock bool) (bool, error) {
	for _, id := range readers {
		var exists bool
		if err := db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM player_characters WHERE campaign_id=$1 AND user_id=$2 AND id=$3)", campaign, owner, id).Scan(&exists); err != nil {
			return false, err
		}
		if !exists {
			return false, nil
		}
	}
	return true, nil
}
func prepareScript(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) (string, error) {
	const reason = "Illusory Script needs your GM-attested writing declaration and actual suitable material in continuous touch."
	if plan.Choice == srd521.ScriptDismiss {
		conditions, e := srd521.DecodeConditions(pc.Stats)
		if e != nil || conditions.IsIncapacitated() {
			return "You cannot dismiss while Incapacitated.", nil
		}
		suffix := ""
		if lock {
			suffix = " FOR UPDATE"
		}
		rows, err := db.Query(ctx, `SELECT id,properties FROM items WHERE campaign_id=$1 AND quantity=1 AND properties#>>'{srd521_illusory_script,caster_id}'=$2 ORDER BY id`+suffix, campaign.ID, pc.ID.String())
		if err != nil {
			return "", err
		}
		defer rows.Close()
		p := &ScriptPlan{}
		plan.Targets = nil
		for rows.Next() {
			var t ScriptTarget
			if err := rows.Scan(&t.ID, &t.Raw); err != nil {
				return "", err
			}
			m, e := srd521.DecodeScriptMark(t.Raw)
			if e != nil || m == nil || m.Caster != pc.ID || m.Script.Material != t.ID || !m.Live(now) {
				continue
			}
			t.Mark = m
			t.Name = m.ItemName
			p.Targets = append(p.Targets, t)
			plan.Targets = append(plan.Targets, CohortTarget{ID: t.ID, Kind: "item", Name: t.Name, Raw: t.Raw})
		}
		if err := rows.Err(); err != nil {
			return "", err
		}
		if len(p.Targets) == 0 {
			return "No live Illusory Script of yours to dismiss.", nil
		}
		plan.Script = p
		return "", nil
	}
	if pc.CurrentLocationID == nil {
		return reason, nil
	}
	var d srd521.ScriptDeclaration
	if !readContact(pc.Stats, srd521.ScriptRulingKey, &d) || d.Validate(*pc.CurrentLocationID) != nil {
		return reason, nil
	}
	seconds := 60
	if srd521.IsRitualChoice(plan.Choice) {
		seconds += 600
	}
	if d.TouchSeconds < seconds {
		return reason, nil
	}
	valid, e := validateScriptReaders(ctx, db, campaign.ID, pc.UserID, d.Readers, lock)
	if e != nil {
		return "", e
	}
	if !valid {
		return reason, nil
	}
	gear, err := readGear(ctx, db, campaign.ID, pc.ID, lock)
	if err != nil {
		return "", err
	}
	p := &ScriptPlan{Declaration: &d}
	for _, g := range gear {
		if g.Quantity != 1 {
			continue
		}
		id := readItemIdentity(g.Properties)
		if id.Unreadable || id.CoinRecord || id.Barding != "" {
			continue
		}
		if g.ID == d.Material {
			var mark *srd521.ScriptMark
			mark, e = srd521.DecodeScriptMark(g.Properties)
			if e != nil || mark != nil {
				continue
			}
			p.Targets = append(p.Targets, ScriptTarget{ID: g.ID, Name: g.Name, Raw: g.Properties})
			continue
		}
	}
	if len(p.Targets) != 1 {
		return reason, nil
	}
	if reason := plan.pickInk(slices.DeleteFunc(gear, func(g gearRecord) bool { return g.ID == d.Material })); reason != "" {
		return reason, nil
	}
	p.Ink = plan.Material
	t := p.Targets[0]
	plan.Targets = []CohortTarget{{ID: t.ID, Kind: "item", Name: t.Name, Raw: t.Raw}}
	plan.Script = p
	return "", nil
}

func ProjectScriptDismiss(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, actor domain.PlayerCharacter, sheet *srd521.CharacterSheet, now int) error {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(actor.Stats, &envelope) != nil || (envelope.Build.Class != "bard" && envelope.Build.Class != "warlock" && envelope.Build.Class != "wizard") {
		return nil
	}
	if sheet.Spellcasting == nil || !srd521.IsSpellCohortFixture(sheet) {
		return nil
	}
	for _, sp := range sheet.Spellcasting.Spells {
		if sp.ID == srd521.IllusoryScriptSpell {
			return nil
		}
	}
	rows, err := db.Query(ctx, `SELECT id,properties FROM items WHERE campaign_id=$1 AND quantity=1 AND properties#>>'{srd521_illusory_script,caster_id}'=$2`, campaign.ID, actor.ID.String())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var raw []byte
		if err = rows.Scan(&id, &raw); err != nil {
			return err
		}
		m, e := srd521.DecodeScriptMark(raw)
		if e != nil || m == nil || m.Caster != actor.ID || m.Script.Material != id || !m.Live(now) {
			continue
		}
		sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, srd521.Spell{ID: srd521.IllusoryScriptSpell, Label: "Illusory Script (dismiss only)", Known: true, Playable: true, ComponentsAvailable: true, SourceID: srd521.ScriptSource, ChoiceRequired: true, Choices: []srd521.SpellChoice{{ID: srd521.ScriptDismiss, Label: "Dismiss your live script without an action or slot", Slotless: true}}})
		return nil
	}
	return rows.Err()
}

// sourceCastRequest preserves the original confirmed action provenance without
// copying private text into a preview or a public history record.
type scriptCastRequest struct {
	ActionID  uuid.UUID    `json:"action_id"`
	Intent    ActionIntent `json:"intent"`
	TargetID  uuid.UUID    `json:"target_id"`
	TargetIDs []uuid.UUID  `json:"target_ids"`
}

func scriptSourceReceipt(ctx context.Context, db statedb.DBTX, campaign, cast uuid.UUID) (*scriptCastRequest, *srd521.CohortCastReceipt, error) {
	var input string
	var raw []byte
	err := db.QueryRow(ctx, `SELECT player_input,final_result#>'{AppliedToolCalls,0,Result,receipt}' FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, cast).Scan(&input, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	encoded, ok := strings.CutPrefix(input, "Prepared action: ")
	var req scriptCastRequest
	var receipt srd521.CohortCastReceipt
	if !ok || json.Unmarshal([]byte(encoded), &req) != nil || json.Unmarshal(raw, &receipt) != nil || req.ActionID != cast || req.Intent.Kind != srd521.SpellCast || receipt.RulesVersion != "srd-5.2.1" || (receipt.SlowCast != nil && receipt.SlowCast.Failed) {
		return nil, nil, nil
	}
	return &req, &receipt, nil
}

// ScriptDispel is a private direct-effect target snapshot. It is not a
// general inventory/creature spell catalogue; explicitly authorized actual
// readable marks only. The successful spell removes the source's writing.
type ScriptDispel struct {
	Target    ScriptTarget
	CastLevel int
}

func readScriptDispel(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, now int, lock bool) (*CohortTarget, error) {
	if pc.CurrentLocationID == nil {
		return nil, nil
	}
	var access srd521.ScriptReadAccess
	if !readContact(pc.Stats, srd521.ScriptReadKey, &access) || !access.Ruling.Valid(*pc.CurrentLocationID) || !access.Ruling.ClearReadWithin(120) || access.Ruling.EffectKnown == nil || !*access.Ruling.EffectKnown || access.Reader != pc.ID {
		return nil, nil
	}
	t, err := ReadScriptTarget(ctx, db, campaign.ID, access.Ruling.Item, *pc.CurrentLocationID, lock)
	if err != nil || t == nil {
		return nil, err
	}
	if t.Holder != access.Holder || t.Mark.CastID != access.CastID || !t.Mark.Live(now) || !currentScriptMeasurement(access, pc, t) {
		return nil, nil
	}
	enc, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	if enc != nil && enc.Status == "active" {
		return nil, nil
	}
	level, err := scriptMarkSourceLevel(ctx, db, campaign.ID, t)
	if err != nil || level == 0 {
		return nil, err
	}
	return &CohortTarget{ID: t.ID, Kind: "script-effect", Name: t.Name + " (Illusory Script effect)", Raw: t.Raw, Distance: *access.Ruling.Distance, ScriptDispel: &ScriptDispel{Target: *t, CastLevel: level}}, nil
}

func scriptMarkSourceLevel(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, t *ScriptTarget) (int, error) {
	req, receipt, err := scriptSourceReceipt(ctx, db, campaign, t.Mark.CastID)
	if err != nil || req == nil {
		return 0, err
	}
	printed, choice, ok := srd521.ParseCohortEntry(req.Intent.EntryID)
	if !ok || printed.ID != srd521.IllusoryScriptSpell || choice == srd521.ScriptDismiss || receipt.Spell != srd521.IllusoryScriptSpell || req.Intent.ActorID != t.Mark.Caster || req.TargetID != t.ID || len(req.TargetIDs) != 0 || req.Intent.SlotLevel != receipt.SlotLevel || receipt.TimeAfter != t.Mark.Started {
		return 0, nil
	}
	expected := fmt.Sprintf("Your original script is written for ten days: %s. Your designated readers see the original; others see your chosen illusion. Ink is consumed.", t.Mark.Script.Original)
	if len(receipt.Results) != 1 || receipt.Results[0].Outcome != expected || receipt.Results[0].Target != t.Mark.ItemName {
		return 0, nil
	}
	level := receipt.SlotLevel
	if level == 0 && srd521.IsRitualChoice(choice) {
		level = 1
	}
	if level < 1 || level > 9 {
		return 0, nil
	}
	return level, nil
}

func currentScriptMeasurement(access srd521.ScriptReadAccess, actor domain.PlayerCharacter, t *ScriptTarget) bool {
	return access.Reader == actor.ID && !access.ReaderUpdated.IsZero() && !access.HolderUpdated.IsZero() && !access.ItemUpdated.IsZero() && actor.UpdatedAt.Equal(access.ReaderUpdated) && t.HolderUpdated.Equal(access.HolderUpdated) && t.ItemUpdated.Equal(access.ItemUpdated)
}

// readInk finds the ink that Illusory Script uses up.
func (p *CohortPlan) readInk(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, lock bool) (string, error) {
	gear, err := readGear(ctx, db, campaign, actor, lock)
	if err != nil {
		return "", err
	}
	return p.pickInk(gear), nil
}

// pickInk takes the cheapest new bottle of ink that is worth 10 GP or more. It returns
// what is missing, or "". An item that casts the spell needs none.
func (p *CohortPlan) pickInk(gear []gearRecord) string {
	if p.Item != nil {
		p.Material = &CohortMaterial{Waived: true}
		return ""
	}
	p.Material = nil
	for _, g := range gear {
		id := readItemIdentity(g.Properties)
		var fields map[string]json.RawMessage
		if g.Quantity != 1 || id.Unreadable || id.CoinRecord || id.Barding != "" || id.Identity != srd521.EquipmentIdentityForSlug("ink") || json.Unmarshal(g.Properties, &fields) != nil || fields[InkUsageKey] != nil {
			continue
		}
		// A new bottle costs 10 GP, unless its record names a higher price.
		value := 10
		if raw, ok := fields["value_gp"]; ok && (json.Unmarshal(raw, &value) != nil || value < 10) {
			continue
		}
		if p.Material == nil || value < p.Material.ValueGP {
			p.Material = &CohortMaterial{ID: g.ID, Quantity: 1, ValueGP: value}
		}
	}
	if p.Material == nil {
		return "Illusory Script consumes a new owned bottle of ink worth 10+ GP."
	}
	return ""
}
