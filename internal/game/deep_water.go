package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const SwimHourKey = "srd521_swim_hour"
const SwimHistoryKey = "srd521_swim_history"

type SwimHourDeclaration struct {
	Actor      uuid.UUID `json:"actor_id"`
	Location   uuid.UUID `json:"location_id"`
	Revision   string    `json:"revision"`
	Depth      *int      `json:"depth_feet"`
	Air        *bool     `json:"air_access"`
	Continuous *bool     `json:"continuous_swim"`
	Check      string    `json:"water_check"`
}

func (d SwimHourDeclaration) Validate() error {
	if d.Actor == uuid.Nil || d.Location == uuid.Nil || d.Revision == "" || d.Depth == nil || *d.Depth <= 0 || d.Air == nil || !*d.Air || d.Continuous == nil || !*d.Continuous {
		return errors.New("Choose a current actor and known water depth, explicitly confirm continuous swimming and breathing for the full hour.")
	}
	switch d.Check {
	case "not-required", "required-unresolved", "required-passed":
		return nil
	}
	return errors.New("Declare whether the water needs an adjudicated movement check.")
}

type SwimHourRuling struct {
	SwimHourDeclaration
	ID        uuid.UUID `json:"id"`
	StartedAt int       `json:"started_at"`
	Basis     string    `json:"basis"`
}

func SwimHourRevision(pc domain.PlayerCharacter, now int, encounter *combat.Encounter) string {
	if pc.CurrentLocationID == nil || pc.Status != "active" || pc.HP <= 0 || now < 0 || encounter != nil && encounter.Status == "active" {
		return ""
	}
	raw, err := json.Marshal([]any{pc, now})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("swim-hour-v1:%x", sha256.Sum256(raw))
}

// SwimHourBasis binds the adjudicated actor facts, excluding only the pending
// declaration itself and the row's administrative update stamp.
func SwimHourBasis(pc domain.PlayerCharacter, now int) string {
	var stats map[string]json.RawMessage
	if json.Unmarshal(pc.Stats, &stats) != nil {
		return ""
	}
	delete(stats, SwimHourKey)
	raw, err := json.Marshal([]any{pc.ID, pc.CampaignID, pc.UserID, pc.Name, pc.HP, pc.MaxHP, pc.Experience, pc.Level, pc.Status, pc.CurrentLocationID, now, stats})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("swim-basis-v1:%x", sha256.Sum256(raw))
}

func ReadSwimHour(stats []byte) (*SwimHourRuling, error) {
	var envelope struct {
		Ruling *SwimHourRuling `json:"srd521_swim_hour"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, err
	}
	r := envelope.Ruling
	if r != nil && (r.ID == uuid.Nil || r.StartedAt < 0 || r.Basis == "" || r.Validate() != nil) {
		return nil, errors.New("Unreadable swimming interval.")
	}
	return r, nil
}
func ReadSwimHistory(stats []byte) ([]srd521.DeepWaterReceipt, error) {
	var envelope struct {
		History []srd521.DeepWaterReceipt `json:"srd521_swim_history"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, err
	}
	for i, r := range envelope.History {
		if r.RulesVersion != "srd-5.2.1" || r.Kind != srd521.DeepWaterSwimHour || r.RulingID == "" || r.DepthFeet <= 0 || r.TimeBefore < 0 || r.TimeAfter-r.TimeBefore != srd521.SwimHourSeconds || r.SwimSpeed < 0 || slices.ContainsFunc(envelope.History[:i], func(old srd521.DeepWaterReceipt) bool { return old.RulingID == r.RulingID }) || (i > 0 && r.TimeBefore < envelope.History[i-1].TimeAfter) {
			return nil, errors.New("Unreadable swimming history.")
		}
		due := srd521.DeepWaterNeedsSave(r.DepthFeet, r.SwimSpeed)
		if due != (r.Save != nil) || r.SwimSpeed > 0 && r.SwimSource == "" || r.Save == nil && r.Exhaustion != nil {
			return nil, errors.New("Unreadable swimming history.")
		}
		if r.Save != nil {
			if r.Save.Kind != srd521.SavingThrow || r.Save.Ability != "constitution" || r.Save.DC == nil || *r.Save.DC != srd521.DeepWaterDC {
				return nil, errors.New("Unreadable swimming save.")
			}
			if r.Save.Outcome == "failure" {
				if r.Exhaustion == nil || r.Exhaustion.Source != srd521.DeepWaterSource || r.Exhaustion.After != r.Exhaustion.Before+1 || r.Exhaustion.Replay {
					return nil, errors.New("Unreadable swimming Exhaustion receipt.")
				}
			} else if r.Save.Outcome != "success" || r.Exhaustion != nil {
				return nil, errors.New("Unreadable swimming outcome.")
			}
		}
	}
	return envelope.History, nil
}

type PreparedSwimHour struct {
	Ruling    *SwimHourRuling
	History   []srd521.DeepWaterReceipt
	SwimSpeed int
	Source    string
	EffectID  string
	Sheet     *srd521.CharacterSheet
	Save      *srd521.Check
}

func prepareSwimHour(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	p.Intent = intent
	result := &StoredAction{Preview: p}
	if !p.Available {
		return result, nil
	}
	p.Available = false
	p.Modifier = nil
	p.Options = []string{}
	p.Reason = "Ask the GM to declare one continuous swimming hour at a known depth."
	if intent.Ability != "" || intent.Skill != "" || intent.EntryID != "" || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil || intent.Load != nil || intent.Craft != nil {
		return result, nil
	}
	if result.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if SwimHourRevision(pc, result.Clock, encounter) == "" {
		p.Reason = "Swimming exposure needs an active character in a known scene outside combat."
		return result, nil
	}
	ruling, err := ReadSwimHour(pc.Stats)
	if err != nil {
		p.Reason = "Swimming ruling unreadable."
		return result, nil
	}
	if ruling == nil {
		return result, nil
	}
	if pc.CurrentLocationID == nil || ruling.Actor != pc.ID || ruling.Location != *pc.CurrentLocationID || ruling.StartedAt != result.Clock || ruling.Basis != SwimHourBasis(pc, result.Clock) {
		p.Reason = "The swimming interval changed; refresh the GM's ruling."
		return result, nil
	}
	var locationOK bool
	if err := database.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM locations WHERE id=$1 AND campaign_id=$2)", ruling.Location, campaign.ID).Scan(&locationOK); err != nil {
		return nil, err
	}
	if !locationOK {
		p.Reason = "Swimming location unavailable."
		return result, nil
	}
	if ruling.Check == "required-unresolved" {
		p.Reason = "The GM must adjudicate the required water movement check first."
		return result, nil
	}
	history, err := ReadSwimHistory(pc.Stats)
	if err != nil || len(history) > 0 && history[len(history)-1].TimeAfter > result.Clock || slices.ContainsFunc(history, func(old srd521.DeepWaterReceipt) bool { return old.RulingID == ruling.ID.String() }) {
		p.Reason = "Swimming history is unavailable."
		return result, nil
	}
	prepared := &PreparedSwimHour{Ruling: ruling, History: history}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || sheet.Speed == nil || sheet.WalkingSpeed() <= 0 {
		p.Reason = "A qualified current walking Speed is required."
		return result, nil
	}
	walk := sheet.WalkingSpeed()
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.IsProne() || conditions.IsIncapacitated() || conditions.Effects().SpeedZero {
		p.Reason = "This actor cannot sustain the declared swim."
		return result, nil
	}
	if _, pending, _ := readDeclaredFall(pc.Stats); pending {
		p.Reason = "Resolve the declared fall first."
		return result, nil
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &envelope) != nil || srd521.ActiveWildShape(&envelope.Build, result.Clock) != nil || srd521.DragonWingsFlyAt(&envelope.Build, sheet, result.Clock) > 0 {
		p.Reason = "Alternate movement requires a separate exposure ruling."
		return result, nil
	}
	if err := ApplyRangerSpellEffects(ctx, database, campaign.ID, pc.ID, result.Clock, sheet); err != nil {
		return nil, err
	}
	if sheet.WalkingSpeed() != walk || sheet.FlySpeed != 0 {
		p.Reason = "A transient or flying Speed does not qualify for this swim."
		return result, nil
	}
	for _, spell := range []string{srd521.HasteSpell, srd521.SlowSpell} {
		effects, err := ReadCohortEffects(ctx, database, campaign.ID, pc.ID, spell, result.Clock)
		if err != nil {
			return nil, err
		}
		if len(effects) > 0 {
			p.Reason = "An unresolved transient Speed affects this swim."
			return result, nil
		}
	}
	current := max(0, walk-srd521.ExhaustionSpeedFeet(sheet.Exhaustion))
	if current <= 0 {
		p.Reason = "A current Speed of zero cannot sustain swimming."
		return result, nil
	}
	fullEnd := result.Clock + srd521.SwimHourSeconds
	aquatic := ActiveAlterSelf(pc.Stats, pc.ID, result.Clock)
	if sheet.SwimSpeed > 0 {
		if sheet.SwimSpeed != walk {
			p.Reason = "Different Swim Speed budgets require adjudication."
			return result, nil
		}
		switch {
		case slices.ContainsFunc(sheet.Speed.Derivation, func(term srd521.Term) bool { return term.SourceID == "srd-5.2.1:content/ranger/roving" }):
			prepared.Source = "srd-5.2.1:content/ranger/roving"
		case slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool {
			return c.ID == srd521.FeatureGiftOfTheDepths && c.SourceID == "srd-5.2.1:content/warlock/invocations/gift-of-the-depths"
		}):
			prepared.Source = "srd-5.2.1:content/warlock/invocations/gift-of-the-depths"
		case aquatic != nil && aquatic.Choice == srd521.AlterSelfAquatic && aquatic.ExpiresAt >= fullEnd:
			prepared.Source, prepared.EffectID = srd521.SourceID(srd521.AlterSelfSpell), aquatic.ID
		default:
			p.Reason = "The Swim Speed has no qualified sustained owner."
			return result, nil
		}
		prepared.SwimSpeed = current
	}
	effect, err := srd521.DecodeFreedomOfMovement(pc.Stats)
	if err != nil {
		p.Reason = "Freedom of Movement effect unreadable."
		return result, nil
	}
	if prepared.SwimSpeed == 0 && effect.Live(result.Clock) && effect.ExpiresAt >= fullEnd {
		prepared.SwimSpeed = current
		prepared.Source = srd521.SourceID(srd521.FreedomOfMovementSpell)
		prepared.EffectID = effect.CastID
	}
	prepared.Sheet = sheet
	p.Options = []string{fmt.Sprintf("Swim continuously for one hour at the GM-declared water depth of %d feet, with breathing and water movement adjudicated. No distance or destination is inferred.", *ruling.Depth)}
	var modifier *srd521.Value
	bless := ""
	if srd521.DeepWaterNeedsSave(*ruling.Depth, prepared.SwimSpeed) {
		if sheet.Exhaustion >= 5 {
			p.Reason = "A potentially lethal swim needs a separate interruption and rescue ruling."
			return result, nil
		}
		check := srd521.Check{Kind: srd521.SavingThrow, Ability: "constitution", Roller: pc.ID.String(), Conditions: &conditions}
		check.Bless, err = BlessCastID(ctx, database, campaign.ID, pc.ID, fullEnd)
		if err != nil {
			return nil, err
		}
		mod, _, err := srd521.CheckModifier(sheet, check)
		if err != nil || sheet.UntrainedArmorBlocks(check.Ability) != "" {
			p.Reason = "Constitution saving throw unavailable."
			return result, nil
		}
		prepared.Save = &check
		modifier = &mod
		bless = check.Bless
		p.Options = append(p.Options, "At the end of the hour, roll a DC 10 Constitution save; failure gives one Exhaustion level. A temporary Swim Speed that does not cover the full interval provides no exemption.")
	} else if *ruling.Depth <= 100 {
		p.Options = append(p.Options, "Water depth is 100 feet or less; no deep-water saving throw.")
	} else {
		p.Options = append(p.Options, fmt.Sprintf("Actual Swim Speed %d feet is qualified for the full hour; no deep-water saving throw.", prepared.SwimSpeed))
	}
	raw, err := json.Marshal([]any{p.ExpectedRevision, ruling, result.Clock, prepared.SwimSpeed, prepared.Source, prepared.EffectID, modifier, bless})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("swim-confirm-v1:%x", sha256.Sum256(raw))
	p.Available = true
	p.Reason = ""
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{srd521.DeepWaterSource}
	if prepared.Source != "" {
		p.SourceIDs = append(p.SourceIDs, prepared.Source)
	}
	result.SwimHour = prepared
	return result, nil
}
