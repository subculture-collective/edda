package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The crafting project ledger (#2114). A start is a coin action on the one coin
// holding (economy.go); a workday records 8 hours for every participant on a
// campaign day the campaign clock has reached. Preparation writes nothing and
// reads only the campaign's own characters. The clock is read, never advanced.

// testCraftProcedures holds the test-only procedures an integration build
// registers. Production code adds nothing to it.
var testCraftProcedures []srd521.CraftProcedure

// CraftProcedures are the qualified procedures.
func CraftProcedures() []srd521.CraftProcedure {
	return append(append(srd521.CraftProcedures(), srd521.EldritchScribingProcedure()), testCraftProcedures...)
}

// MagicMaterialCheck is a private GM-only receipt for a saved percentile.
type MagicMaterialCheck struct {
	ActionID   uuid.UUID `json:"action_id"`
	LocationID uuid.UUID `json:"location_id"`
	Settlement string    `json:"settlement"`
	Day        int       `json:"day"`
	Percentile int       `json:"percentile"`
	Available  bool      `json:"available"`
}

// CraftRuling is one typed GM ruling. It is open until a start attaches it to
// the project that relied on it.
type CraftRuling struct {
	ID            uuid.UUID           `json:"id"`
	CharacterID   uuid.UUID           `json:"actor_id"`
	Procedure     string              `json:"procedure"`
	Product       string              `json:"product"`
	ProjectID     *uuid.UUID          `json:"project_id,omitempty"`
	Kind          string              `json:"kind"`
	Value         json.RawMessage     `json:"value"`
	GMUserID      uuid.UUID           `json:"gm_user_id"`
	Disclosed     bool                `json:"disclosed"`
	Status        string              `json:"status"`
	MaterialCheck *MagicMaterialCheck `json:"material_check,omitempty"`
}

const craftRulingColumns = `id,character_id,procedure,product,project_id,kind,value,gm_user_id,disclosed,status`

// ReadCraftRulings returns the campaign's rulings that are not withdrawn,
// oldest first.
func ReadCraftRulings(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, lock bool) ([]CraftRuling, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT `+craftRulingColumns+` FROM srd521_crafting_rulings WHERE campaign_id=$1 AND status<>'withdrawn' ORDER BY created_at,id`+locking, campaignID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (CraftRuling, error) {
		var r CraftRuling
		err := row.Scan(&r.ID, &r.CharacterID, &r.Procedure, &r.Product, &r.ProjectID, &r.Kind, &r.Value, &r.GMUserID, &r.Disclosed, &r.Status)
		return r, err
	})
}

// CraftProject is one saved project.
type CraftProject struct {
	ID          uuid.UUID
	CharacterID uuid.UUID
	Descriptor  srd521.CraftDescriptor
	StartedDay  int
	Revision    int
	Completed   bool
	ItemID      *uuid.UUID
	// Workdays are the campaign days recorded, in order.
	Workdays []int
	// DaysHidden reports that an undisclosed ruling set the day count.
	DaysHidden bool
}

// Ledger is the project as the rules check it.
func (p CraftProject) Ledger() srd521.CraftLedger {
	return srd521.CraftLedger{Descriptor: p.Descriptor, StartedDay: p.StartedDay, Workdays: p.Workdays, Completed: p.Completed}
}

// ReadCraftProjects returns one character's projects, oldest first.
func ReadCraftProjects(ctx context.Context, database statedb.DBTX, campaignID, characterID uuid.UUID, lock bool) ([]CraftProject, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE OF p"
	}
	rows, err := database.Query(ctx, `SELECT p.id,p.character_id,p.descriptor,p.started_day,p.revision,p.status='completed',p.item_id,
 ARRAY(SELECT DISTINCT w.day FROM srd521_crafting_workdays w WHERE w.project_id=p.id ORDER BY w.day),
 EXISTS(SELECT 1 FROM srd521_crafting_rulings r WHERE r.project_id=p.id AND r.kind=$3 AND NOT r.disclosed)
 FROM srd521_crafting_projects p WHERE p.campaign_id=$1 AND p.character_id=$2 ORDER BY p.created_at,p.id`+locking, campaignID, characterID, srd521.RulingDayCount)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (CraftProject, error) {
		var p CraftProject
		var descriptor []byte
		var days []int32
		if err := row.Scan(&p.ID, &p.CharacterID, &descriptor, &p.StartedDay, &p.Revision, &p.Completed, &p.ItemID, &days, &p.DaysHidden); err != nil {
			return p, err
		}
		for _, day := range days {
			p.Workdays = append(p.Workdays, int(day))
		}
		return p, json.Unmarshal(descriptor, &p.Descriptor)
	})
}

// craftParticipant is one character as the ledger reads it.
type craftParticipant struct {
	ID                       uuid.UUID
	Name                     string
	Status                   string
	HP                       int
	Tool                     string
	Stats                    []byte
	Level, MaxHP, Experience int
}

func (p craftParticipant) able() bool { return p.Status == "active" && p.HP > 0 }

// readCraftParticipants returns the named characters of this campaign, in the
// order asked for. missing reports a character that is not in the campaign.
func readCraftParticipants(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, ids []uuid.UUID, lock bool) (out []craftParticipant, missing bool, err error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,name,status,hp,COALESCE(stats->'srd521_creation'->>'tool',''),stats,level,max_hp,experience FROM player_characters WHERE campaign_id=$1 AND id=ANY($2) ORDER BY id`+locking, campaignID, ids)
	if err != nil {
		return nil, false, err
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (craftParticipant, error) {
		var p craftParticipant
		err := row.Scan(&p.ID, &p.Name, &p.Status, &p.HP, &p.Tool, &p.Stats, &p.Level, &p.MaxHP, &p.Experience)
		return p, err
	})
	if err != nil {
		return nil, false, err
	}
	for _, id := range ids {
		i := slices.IndexFunc(found, func(p craftParticipant) bool { return p.ID == id })
		if i < 0 {
			return nil, true, nil
		}
		out = append(out, found[i])
	}
	return out, false, nil
}

func craftWorkers(participants []craftParticipant) []srd521.CraftWorker {
	out := []srd521.CraftWorker{}
	for _, p := range participants {
		w := srd521.CraftWorker{ID: p.ID.String(), Name: p.Name, ToolProficiency: p.Tool, ClericScribe: srd521.ClericScribing(nil, nil, 0)}
		// Use the protected projection as-is. The ledger must not infer a skill
		// proficiency from a numerical modifier or spell preparation from list data.
		if sheet, err := srd521.Project(p.Stats, p.Level, p.HP, p.MaxHP, p.Experience); err == nil {
			for _, term := range sheet.Skills["arcana"].Derivation {
				if slices.Contains([]string{"srd-5.2.1:content/character/skill-proficiencies", "srd-5.2.1:content/character/expertise", "srd-5.2.1:content/feats/skilled", "srd-5.2.1:content/bard/college-of-lore/bonus-proficiencies", "srd-5.2.1:content/bard/expertise"}, term.SourceID) {
					w.Arcana = true
				}
			}
			if w.Arcana {
				w.ScribedCantrip = nativeEldritchScribe(p, sheet)
			}
			w.ClericScribe = clericScribe(p, sheet)
			if sheet.Spellcasting != nil && hasClericPreparation(p.Stats) {
				for _, spell := range sheet.Spellcasting.Spells {
					if spell.ID == "detect-magic" && spell.Prepared && spell.Playable {
						w.PreparedDetectMagic = true
					}
				}
			}
		}
		out = append(out, w)
	}
	return out
}

// craftOwned returns exact crafting-tool identities the character can use now:
// an owned tool stowed in a Backpack or loaded on a carrier isn't ready to use.
func craftOwned(ctx context.Context, database statedb.DBTX, campaignID, characterID uuid.UUID, lock bool, tools []string) ([]string, error) {
	if len(tools) == 0 {
		return nil, nil
	}
	transports, err := ReadTransports(ctx, database, campaignID, lock)
	if err != nil {
		return nil, err
	}
	gear, err := readGear(ctx, database, campaignID, characterID, lock)
	if err != nil {
		return nil, err
	}
	return accessibleCraftTools(transports, gear, tools)
}

func accessibleCraftTools(transports []Transport, gear []gearRecord, tools []string) ([]string, error) {
	var out []string
	for _, item := range gear {
		identity := readItemIdentity(item.Properties)
		if identity.Unreadable || identity.Identity == "" || !slices.Contains(tools, identity.Identity) || carrierOf(transports, item.ID) != nil {
			continue
		}
		bag, err := packedOwner(gear, item.ID)
		if err != nil {
			return nil, err
		}
		if bag == uuid.Nil {
			out = append(out, identity.Identity)
		}
	}
	return out, nil
}

// craftProposal gathers one proposed start: the workers, the crafter's items and
// the open rulings of the kinds the procedure accepts, keyed by kind.
func craftProposal(procedure srd521.CraftProcedure, product string, characterID uuid.UUID, workers []craftParticipant, owned []string, rulings []CraftRuling) (srd521.CraftProposal, map[string]CraftRuling, error) {
	proposal := srd521.CraftProposal{Product: product, Workers: craftWorkers(workers), Owned: owned, Rulings: map[string]srd521.CraftRulingValue{}}
	open := map[string]CraftRuling{}
	for _, r := range rulings {
		if r.Status != "open" || r.CharacterID != characterID || r.Product != product || r.Procedure != procedure.ID || !slices.Contains(procedure.RulingKinds, r.Kind) {
			continue
		}
		value, err := srd521.ParseCraftRuling(r.Kind, r.Value)
		if err != nil {
			return proposal, nil, err
		}
		proposal.Rulings[r.Kind], open[r.Kind] = value, r
	}
	return proposal, open, nil
}

// CraftStartPlan is the project a paid start opens and the rulings it attaches.
type CraftStartPlan struct {
	Descriptor        srd521.CraftDescriptor
	StartedDay        int
	Rulings           []CraftRuling
	IncorporatedPlate uuid.UUID
}

const hiddenDaysText = "The GM set the number of workdays and has not disclosed it."

func (p CraftStartPlan) daysHidden() bool {
	return slices.ContainsFunc(p.Rulings, func(r CraftRuling) bool { return r.Kind == srd521.RulingDayCount && !r.Disclosed })
}

// craftStart opens one project and pays its cost once, through the same payment
// every coin action uses. EntryID is the product's catalogue variant ID.
func (e *economyPreparation) craftStart(ctx context.Context) error {
	procedure, ok := srd521.CraftProcedureFor(CraftProcedures(), e.intent.EntryID)
	if !ok {
		return e.refuse(srd521.CraftRefusalFor(e.intent.EntryID))
	}
	ids := []uuid.UUID{e.pc.ID}
	if c := e.intent.Craft; c != nil {
		if c.Day != 0 || c.Hours != 0 {
			return e.refuse("A start records no workday.")
		}
		if len(c.Assistants) > srd521.MaxCraftAssistants || slices.Contains(c.Assistants, e.pc.ID) || hasRepeat(c.Assistants) {
			return e.refuse(fmt.Sprintf("Name each assistant once, never the crafter, and at most %d.", srd521.MaxCraftAssistants))
		}
		assistants := slices.Clone(c.Assistants)
		slices.SortFunc(assistants, compareUUID)
		ids = append(ids, assistants...)
	}
	workers, missing, err := readCraftParticipants(ctx, e.database, e.campaign.ID, ids, e.lock)
	if err != nil {
		return err
	}
	if missing || slices.ContainsFunc(workers, func(p craftParticipant) bool { return !p.able() }) {
		return e.refuse("Every participant must be an active, conscious character of this campaign.")
	}
	owned, err := craftOwned(ctx, e.database, e.campaign.ID, e.pc.ID, e.lock, procedure.Tools)
	if err != nil {
		return err
	}
	rulings, err := ReadCraftRulings(ctx, e.database, e.campaign.ID, e.lock)
	if err != nil {
		return err
	}
	proposal, open, err := craftProposal(procedure, e.intent.EntryID, e.pc.ID, workers, owned, rulings)
	if err != nil {
		return err
	}
	descriptor, err := procedure.Describe(proposal)
	var refusal srd521.CraftRefusal
	if errors.As(err, &refusal) {
		return e.refuse(refusal.Error())
	}
	if err != nil {
		return err
	}
	if err := descriptor.Validate(CraftProcedures()); err != nil {
		return e.refuse("Cannot start: " + err.Error() + ".")
	}
	// The descriptor's participants are exactly the prepared ones.
	if !slices.EqualFunc(descriptor.Participants, ids, func(a string, b uuid.UUID) bool { return a == b.String() }) {
		return e.refuse("The procedure does not take these participants.")
	}
	today, err := campaignDay(ctx, e.database, e.campaign.ID)
	if err != nil {
		return err
	}
	plan := &CraftStartPlan{Descriptor: descriptor, StartedDay: today, Rulings: []CraftRuling{}}
	if descriptor.Product.Identity == srd521.PlusOnePlateIdentity {
		e.say("Pay 3500 GP including the base Plate Armor, or name coins netting 2000 GP to incorporate one owned, unequipped Plate Armor made by a completed crafting project.")
		tender := e.tender()
		paid, paidErr := tender.Paid.ValueCP()
		change, changeErr := tender.Change.ValueCP()
		if paidErr == nil && changeErr == nil && paid-change == srd521.MagicPlateMaterialsCP {
			plate, reason, err := readCraftedPlate(ctx, e.database, e.campaign.ID, e.pc.ID, e.lock)
			if err != nil {
				return err
			}
			if reason != "" {
				return e.refuse(reason)
			}
			plan.IncorporatedPlate = plate
			descriptor.CostCP = srd521.MagicPlateMaterialsCP
			plan.Descriptor = descriptor
			e.say("This choice consumes the one owned, unequipped crafted Plate Armor at the start.")
		}
	}
	for _, kind := range descriptor.Rulings {
		ruling, ok := open[kind]
		if !ok {
			return fmt.Errorf("procedure %s relied on a missing %s ruling", procedure.ID, kind)
		}
		plan.Rulings = append(plan.Rulings, ruling)
	}
	e.preview.SourceIDs = append(slices.Clone(descriptor.SourceIDs), srd521.CoinSourceID)
	names := []string{}
	for _, w := range workers {
		names = append(names, w.Name)
	}
	days := fmt.Sprintf("%d %s of %d hours, which need not be consecutive.", descriptor.Days, plural(descriptor.Days, "workday"), srd521.CraftWorkdayHours)
	if plan.daysHidden() {
		days = hiddenDaysText
	}
	e.say("%s: pay %s once, now. %s Participants: %s. Nothing is refunded, and no item exists until the last workday.", descriptor.Product.Name, srd521.FormatCoinValue(descriptor.CostCP), days, strings.Join(names, ", "))
	if spell, ok := srd521.ScribableSpellFor(descriptor.Product.Identity); ok {
		e.say("Have %s prepared on every workday, and record each one on the campaign day you work it.", spell.Name)
		if c := spell.Component; c != nil && c.Consumed {
			e.say("Have %s at hand on every workday; the last one uses it up.", c.Text())
		} else if c != nil {
			e.say("Have %s at hand on every workday. It is not used up.", c.Text())
		}
	}
	if ok, err := e.pay(ctx, descriptor.CostCP); err != nil || !ok {
		return err
	}
	e.plan.Craft = plan
	e.plan.Receipt.Item = descriptor.Product.Name
	e.plan.Receipt.Reason = "A crafting project was started and its cost paid once. It creates no item yet."
	e.plan.Receipt.SourceIDs = descriptor.SourceIDs
	e.plan.Narrative = fmt.Sprintf("%s started a crafting project: %s.", e.pc.Name, descriptor.Product.Name)
	return nil
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// campaignDay is the campaign clock's current day, counted from 1.
func campaignDay(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID) (int, error) {
	now, err := ReadSpellClock(ctx, database, campaignID)
	return now/86400 + 1, err
}

// CraftWorkPlan is one prepared workday.
type CraftWorkPlan struct {
	Project      CraftProject
	Participants []uuid.UUID
	Day          int
	Hours        int
	Completes    bool
	// Scribe is what a completed scroll keeps, Material the component the
	// completion uses up, and Ruling the open GM ruling this workday relies on.
	Scribe    *srd521.ScribeValues `json:",omitempty"`
	Material  *CohortMaterial      `json:",omitempty"`
	Ruling    *CraftRuling         `json:",omitempty"`
	Receipt   srd521.CraftReceipt
	Narrative string
}

// prepareCraftWorkday prepares one workday of the actor's own project. EntryID
// names the project. It revalidates the tool, every proficiency and the clock.
func prepareCraftWorkday(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	preview := &ActionPreview{Intent: intent, RulesVersion: campaign.RulesVersion, Targets: []ActionTarget{}, Options: []string{}, Costs: []ActionCost{}, SourceIDs: []string{}, CostStatus: srd521.CraftCostStatus}
	result := &StoredAction{Preview: preview}
	refuse := func(reason string) (*StoredAction, error) {
		preview.Reason = reason
		return result, nil
	}
	say := func(format string, args ...any) {
		preview.Options = append(preview.Options, fmt.Sprintf(format, args...))
	}
	switch {
	case pc.ID == uuid.Nil || intent.ActorID != pc.ID || pc.CampaignID != campaign.ID:
		return refuse("This character action is unavailable.")
	case campaign.RulesVersion != domain.RulesVersionSRD521:
		return refuse("Crafting requires an SRD 5.2.1 campaign.")
	case campaign.Status != domain.CampaignStatusActive || pc.Status != "active" || pc.HP <= 0:
		return refuse("This character cannot prepare actions in its current state.")
	case intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil || intent.Load != nil:
		return refuse("Choose a supported workday.")
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		return refuse("Crafting during an encounter is not supported.")
	}
	projects, err := ReadCraftProjects(ctx, database, campaign.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(projects, func(p CraftProject) bool { return p.ID.String() == intent.EntryID })
	if i < 0 {
		return refuse("Choose one of your own crafting projects.")
	}
	project := projects[i]
	d := project.Descriptor
	if err := d.Validate(CraftProcedures()); err != nil {
		return refuse("Cannot work on this project: " + err.Error() + ".")
	}
	preview.SourceIDs = d.SourceIDs
	today, err := campaignDay(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	switch {
	case project.Completed:
		say("%s: complete.", d.Product.Name)
	case project.DaysHidden:
		say("%s: %d %s recorded. %s", d.Product.Name, len(project.Workdays), plural(len(project.Workdays), "workday"), hiddenDaysText)
	default:
		say("%s: %d of %d workdays recorded.", d.Product.Name, len(project.Workdays), d.Days)
	}
	ids := []uuid.UUID{}
	for _, text := range d.Participants {
		id, err := uuid.Parse(text)
		if err != nil {
			return nil, fmt.Errorf("saved participant of project %s: %w", project.ID, err)
		}
		ids = append(ids, id)
	}
	choice := CraftSelection{}
	if intent.Craft != nil {
		choice = *intent.Craft
	}
	if len(choice.Assistants) > 0 {
		return refuse("A project's participants are fixed when it starts.")
	}
	if !project.Completed && choice.Day == 0 && choice.Hours == 0 {
		return refuse(fmt.Sprintf("Name the campaign day worked and its %d hours. It is day %d.", srd521.CraftWorkdayHours, today))
	}
	busyRows, err := database.Query(ctx, `SELECT c.name FROM srd521_crafting_workdays w JOIN player_characters c ON c.id=w.character_id AND c.campaign_id=w.campaign_id WHERE w.campaign_id=$1 AND w.day=$2 AND w.character_id=ANY($3) ORDER BY c.name,c.id`, campaign.ID, choice.Day, ids)
	if err != nil {
		return nil, err
	}
	busy, err := pgx.CollectRows(busyRows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if err := project.Ledger().CheckWorkday(choice.Day, choice.Hours, today, busy); err != nil {
		return refuse("Cannot record: " + err.Error() + ".")
	}
	// The current sheet proves current preparation, not preparation on an
	// earlier day. No historical spell-preparation record is available.
	if d.Product.Identity == srd521.MagicDetectionWandIdentity && choice.Day != today {
		return refuse("A Wand of Magic Detection workday must be recorded on the current campaign day: earlier Detect Magic preparation cannot be verified.")
	}
	spell, scribing := srd521.ScribableSpellFor(d.Product.Identity)
	if scribing && choice.Day != today {
		return refuse("Record a scribing workday on the current campaign day: earlier spell preparation cannot be verified.")
	}
	workers, missing, err := readCraftParticipants(ctx, database, campaign.ID, ids, lock)
	if err != nil {
		return nil, err
	}
	if missing || slices.ContainsFunc(workers, func(p craftParticipant) bool { return !p.able() }) {
		return refuse("Every participant must be an active, conscious character of this campaign.")
	}
	var tools []string
	if d.Tool != "" {
		tools = []string{d.Tool}
	} else if scribing {
		tools = []string{srd521.CalligraphersSuppliesIdentity}
	}
	owned, err := craftOwned(ctx, database, campaign.ID, pc.ID, lock, tools)
	if err != nil {
		return nil, err
	}
	projectWorkers := craftWorkers(workers)
	if err := d.CheckRequirements(projectWorkers, owned); err != nil {
		return refuse("Cannot record: " + err.Error() + ".")
	}
	names := []string{}
	for _, w := range workers {
		names = append(names, w.Name)
	}
	completes := project.Ledger().Completes()
	say("Record %d hours on campaign day %d for %s. The campaign clock does not advance.", choice.Hours, choice.Day, strings.Join(names, ", "))
	// Saying so before the confirmation would reveal an undisclosed day count.
	if completes && !project.DaysHidden {
		say("This is the last workday: one %s is created. Creating it neither equips nor uses it.", d.Product.Name)
	}
	plan := &CraftWorkPlan{Project: project, Participants: ids, Day: choice.Day, Hours: choice.Hours, Completes: completes,
		Receipt: srd521.CraftReceipt{RulesVersion: "srd-5.2.1", Kind: intent.Kind, Item: d.Product.Name, Day: choice.Day, Hours: choice.Hours, Participants: names, Completed: completes, SourceIDs: d.SourceIDs}}
	if completes {
		plan.Receipt.Reason = "The last workday completed the project and created one item."
		plan.Narrative = fmt.Sprintf("%s completed a crafting project: %s.", pc.Name, d.Product.Name)
	} else {
		plan.Receipt.Reason = "A workday was recorded."
		plan.Narrative = fmt.Sprintf("%s recorded a workday on campaign day %d: %s.", pc.Name, choice.Day, d.Product.Name)
	}
	if d.Procedure == srd521.ProcedureEldritchScribing {
		if choice.Day != today || len(projectWorkers) != 1 || !projectWorkers[0].Arcana || projectWorkers[0].ScribedCantrip == nil || !completes {
			return refuse("Scribe on the current campaign day with the original qualified crafter; earlier spell knowledge cannot be verified.")
		}
		plan.Scribe = projectWorkers[0].ScribedCantrip
	}
	if scribing {
		reason, notes, err := scribeDay(ctx, database, campaign.ID, plan, spell, projectWorkers[0], lock)
		if err != nil {
			return nil, err
		}
		if reason != "" {
			return refuse(reason)
		}
		preview.Options = append(preview.Options, notes...)
	}
	// The revision binds the request to everything it was prepared from,
	// including the clock's current day.
	encoded, err := json.Marshal([]any{campaign, pc, intent, plan, workers, today})
	if err != nil {
		return nil, err
	}
	preview.ExpectedRevision = fmt.Sprintf("craft-v1:%x", sha256.Sum256(encoded))
	preview.Available = true
	result.Work = plan
	return result, nil
}

// craftRelevant reports whether the sheet shows crafting: the character has a
// project, or the proficiency or tool of a qualified procedure.
func craftRelevant(self craftParticipant, owned []string, projects int) (bool, error) {
	if w := craftWorkers([]craftParticipant{self})[0]; w.Arcana && (w.ScribedCantrip != nil || len(w.ClericScribe.Spells) > 0) {
		return true, nil
	}
	if projects > 0 {
		return true, nil
	}
	for _, procedure := range CraftProcedures() {
		for _, tool := range procedure.Tools {
			if slices.Contains(owned, tool) {
				return true, nil
			}
			listing, err := srd521.EquipmentListingFor(tool)
			if err != nil {
				return false, err
			}
			if (srd521.CraftWorker{ToolProficiency: self.Tool}).ProficientWith(listing.Name) {
				return true, nil
			}
		}
	}
	return false, nil
}

// ReadSheetCrafting is the owner-only crafting state of one character. It is nil
// when nothing about crafting applies to it.
func ReadSheetCrafting(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, pc domain.PlayerCharacter) (*srd521.SheetCrafting, error) {
	projects, err := ReadCraftProjects(ctx, database, campaignID, pc.ID, false)
	if err != nil {
		return nil, err
	}
	var tools []string
	for _, procedure := range CraftProcedures() {
		tools = append(tools, procedure.Tools...)
	}
	owned, err := craftOwned(ctx, database, campaignID, pc.ID, false, tools)
	if err != nil {
		return nil, err
	}
	rows, err := database.Query(ctx, `SELECT id,name,status,hp,COALESCE(stats->'srd521_creation'->>'tool',''),stats,level,max_hp,experience FROM player_characters WHERE campaign_id=$1 ORDER BY name,id`, campaignID)
	if err != nil {
		return nil, err
	}
	characters, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (craftParticipant, error) {
		var p craftParticipant
		err := row.Scan(&p.ID, &p.Name, &p.Status, &p.HP, &p.Tool, &p.Stats, &p.Level, &p.MaxHP, &p.Experience)
		return p, err
	})
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(characters, func(p craftParticipant) bool { return p.ID == pc.ID })
	if i < 0 {
		return nil, nil
	}
	self := characters[i]
	relevant, err := craftRelevant(self, owned, len(projects))
	if err != nil || !relevant {
		return nil, err
	}
	rulings, err := ReadCraftRulings(ctx, database, campaignID, false)
	if err != nil {
		return nil, err
	}
	today, err := campaignDay(ctx, database, campaignID)
	if err != nil {
		return nil, err
	}
	out := &srd521.SheetCrafting{Day: today, Options: []srd521.SheetCraftOption{}, Projects: []srd521.SheetCraftProject{}}
	assistants := false
	for _, procedure := range CraftProcedures() {
		assistants = assistants || procedure.Assistants
		for _, offering := range procedure.Products {
			option := srd521.SheetCraftOption{Product: offering.Identity, Name: offering.Name, Assistants: procedure.Assistants}
			proposal, open, err := craftProposal(procedure, offering.Identity, pc.ID, []craftParticipant{self}, owned, rulings)
			if err != nil {
				return nil, err
			}
			descriptor, err := procedure.Describe(proposal)
			var refusal srd521.CraftRefusal
			switch {
			case errors.As(err, &refusal):
				option.Unavailable = refusal.Error()
			case err != nil:
				return nil, err
			default:
				option.CostCP, option.Days = descriptor.CostCP, descriptor.Days
				if slices.Contains(descriptor.Rulings, srd521.RulingDayCount) && !open[srd521.RulingDayCount].Disclosed {
					option.Days = 0
				}
			}
			out.Options = append(out.Options, option)
		}
	}
	names := map[string]string{}
	for _, c := range characters {
		names[c.ID.String()] = c.Name
		if assistants && c.ID != pc.ID && c.able() {
			out.Assistants = append(out.Assistants, srd521.SheetCraftAssistant{ID: c.ID.String(), Name: c.Name})
		}
	}
	for _, p := range projects {
		saved := srd521.SheetCraftProject{ID: p.ID.String(), Name: p.Descriptor.Product.Name, Procedure: p.Descriptor.Procedure, Participants: []string{}, StartedDay: p.StartedDay, Workdays: []int{}, Completed: p.Completed}
		saved.Workdays = append(saved.Workdays, p.Workdays...)
		for _, id := range p.Descriptor.Participants {
			saved.Participants = append(saved.Participants, names[id])
		}
		if !p.DaysHidden || p.Completed {
			saved.RequiredDays = p.Descriptor.Days
		}
		out.Projects = append(out.Projects, saved)
	}
	for _, r := range rulings {
		if r.CharacterID != pc.ID || !r.Disclosed {
			continue
		}
		value, err := srd521.ParseCraftRuling(r.Kind, r.Value)
		if err != nil {
			return nil, err
		}
		name := r.Product
		if procedure, ok := srd521.CraftProcedureFor(CraftProcedures(), r.Product); ok {
			name = craftProductName(procedure, r.Product)
		}
		out.Rulings = append(out.Rulings, srd521.SheetCraftRuling{Product: name, Text: srd521.DescribeCraftRuling(r.Kind, value)})
	}
	return out, nil
}

func craftProductName(procedure srd521.CraftProcedure, product string) string {
	for _, o := range procedure.Products {
		if o.Identity == product {
			return o.Name
		}
	}
	return product
}

// CraftProductName names a product a qualified procedure makes.
func CraftProductName(product string) string {
	procedure, _ := srd521.CraftProcedureFor(CraftProcedures(), product)
	return craftProductName(procedure, product)
}

// Only the actual Cleric preparation owner supplies the wand's prepared spell.
func hasClericPreparation(stats []byte) bool {
	var wrapped struct {
		SRD521 *srd521.Build `json:"srd521"`
	}
	return json.Unmarshal(stats, &wrapped) == nil && wrapped.SRD521 != nil && wrapped.SRD521.Class == "cleric" && wrapped.SRD521.Multiclass == nil && wrapped.SRD521.Casting != nil && wrapped.SRD521.Casting.SpellCohort != nil && wrapped.SRD521.Casting.SpellCohort.Profile == srd521.ClericCastProfile && wrapped.SRD521.Casting.SpellCohort.Entitled && slices.Contains(wrapped.SRD521.Casting.SpellCohort.Spells, "detect-magic")
}

// Read the actual incorporated item from its ledger provenance, not its name
// or an editable inventory property alone. There can be no ambiguous choice.
func readCraftedPlate(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, lock bool) (uuid.UUID, string, error) {
	query := `SELECT i.id FROM items i JOIN srd521_crafting_projects p ON p.item_id=i.id AND p.campaign_id=i.campaign_id
 WHERE i.campaign_id=$1 AND i.player_character_id=$2 AND i.quantity=1 AND NOT i.equipped
 AND i.properties->>'srd521_item'=$3 AND p.product=$3 AND p.procedure=$4 AND p.status='completed'
 AND i.properties->'srd521_acquisition'->>'crafting_receipt'=p.completion_action::text ORDER BY i.id`
	if lock {
		query += " FOR UPDATE OF i"
	}
	rows, err := db.Query(ctx, query, campaign, actor, srd521.PlateArmorIdentity, srd521.ProcedureNonmagicalCrafting)
	if err != nil {
		return uuid.Nil, "", err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return uuid.Nil, "", err
	}
	if len(ids) != 1 {
		return uuid.Nil, "Incorporation requires exactly one owned, unequipped Plate Armor made by a completed nonmagical crafting project.", nil
	}
	transports, err := ReadTransports(ctx, db, campaign, lock)
	if err != nil {
		return uuid.Nil, "", err
	}
	if carrierOf(transports, ids[0]) != nil {
		return uuid.Nil, "Unload the crafted Plate Armor before incorporating it.", nil
	}
	return ids[0], "", nil
}
