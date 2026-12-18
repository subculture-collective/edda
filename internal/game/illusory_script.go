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
)

type ScriptTarget struct {
	ID     uuid.UUID
	Holder uuid.UUID
	Name   string
	Raw    []byte
	Mark   *srd521.ScriptMark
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
	err := db.QueryRow(ctx, `SELECT i.name,i.properties,p.id FROM items i JOIN player_characters p ON p.id=i.player_character_id AND p.campaign_id=i.campaign_id WHERE i.id=$1 AND i.campaign_id=$2 AND i.quantity=1 AND p.current_location_id=$3`+suffix, item, campaign, location).Scan(&t.Name, &t.Raw, &t.Holder)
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
	t, err := ReadScriptTarget(ctx, db, campaign.ID, r.Item, r.Location, false)
	if err != nil || t == nil {
		return err
	}
	if t.Holder != access.Holder || t.Mark.CastID != access.CastID || t.Mark.Started > now {
		return nil
	}
	view := t.Mark.View(reader.ID, now)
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
		var fields map[string]json.RawMessage
		if json.Unmarshal(g.Properties, &fields) != nil {
			continue
		}
		if id.Identity != srd521.EquipmentIdentityForSlug("ink") || fields[InkUsageKey] != nil {
			continue
		}
		// A new ordinary source ink bottle costs 10 GP. An explicit higher
		// authoritative priced record is also accepted, never a cheaper one.
		value := 10
		if raw, ok := fields["value_gp"]; ok && (json.Unmarshal(raw, &value) != nil || value < 10) {
			continue
		}
		if p.Ink == nil || value < p.Ink.ValueGP {
			p.Ink = &CohortMaterial{ID: g.ID, Quantity: 1, ValueGP: value}
		}
	}
	if len(p.Targets) != 1 {
		return reason, nil
	}
	if p.Ink == nil {
		return "Illusory Script consumes a new owned bottle of ink worth 10+ GP.", nil
	}
	t := p.Targets[0]
	plan.Targets = []CohortTarget{{ID: t.ID, Kind: "item", Name: t.Name, Raw: t.Raw}}
	plan.Material = p.Ink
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
