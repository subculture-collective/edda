package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const (
	// SceneSleight is the subject of a lock, a trap or a pocket. Its choice is the task.
	SceneSleight = "sleight-of-hand"
	// SleightKey holds the storyteller's answer about it, with a DC that the player never sees.
	SleightKey     = "srd521_sleight"
	sleightProfile = "sleight-v1"
	sleightReach   = 5
	sleightWhatMax = 120
)

// SleightRuling is what the storyteller said of the thing that the character works on.
type SleightRuling struct {
	Profile  string    `json:"profile"`
	Location uuid.UUID `json:"location_id"`
	Fight    uuid.UUID `json:"encounter_id"`
	Pose     string    `json:"pose"`
	Task     string    `json:"task"`
	What     string    `json:"what"`
	From     uuid.UUID `json:"from"`
	Possible bool      `json:"possible"`
	Why      string    `json:"why"`
	DC       int       `json:"dc"`
}

// Sleight is a prepared Sleight of Hand.
type Sleight struct {
	Task      srd521.SleightTask
	FastHands bool
	What      string
	From      string
	DC        int
	Check     srd521.Check
}

// readSleight reads the answer for a task of this fight, or nil. A foe that moved since makes
// it stale, which now says.
func readSleight(stats []byte, location *uuid.UUID, enc *combat.Encounter, task string) (r *SleightRuling, now bool) {
	var stored map[string]json.RawMessage
	r = &SleightRuling{}
	if location == nil || enc == nil || json.Unmarshal(stats, &stored) != nil ||
		!exactFields(stored[SleightKey], "profile", "location_id", "encounter_id", "pose", "task", "what", "from", "possible", "why", "dc") || json.Unmarshal(stored[SleightKey], r) != nil {
		return nil, false
	}
	if r.Profile != sleightProfile || r.Location != *location || r.Fight != enc.ID || r.Task != task || r.What == "" ||
		(task == srd521.PickPocket) != (r.From != uuid.Nil) || r.Possible != (r.DC >= 1 && r.DC <= srd521.SleightDCMax) {
		return nil, false
	}
	return r, r.Pose == ScenePose(location, enc)
}

// WaitingSleight is the task whose failed check waits for a choice, or nil when what the
// storyteller said of it is gone.
func WaitingSleight(pc domain.PlayerCharacter, encounter *combat.Encounter, entry string) *Sleight {
	task, fast, ok := srd521.ParseSleight(entry)
	r, _ := readSleight(pc.Stats, pc.CurrentLocationID, encounter, task.ID)
	if !ok || r == nil || !r.Possible {
		return nil
	}
	return &Sleight{Task: task, FastHands: fast, What: r.What, From: encounterActorName(encounter, r.From), DC: r.DC}
}

// prepareSleight previews picking a lock, disarming a trap or picking a pocket in a fight.
func prepareSleight(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, result *StoredAction) error {
	p := result.Preview
	refuse := func(reason string) error { p.Available, p.Reason = false, reason; return nil }
	task, fast, ok := srd521.ParseSleight(intent.EntryID)
	if !ok || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.ItemID != uuid.Nil {
		return refuse("Choose to pick a lock, disarm a trap or pick a pocket.")
	}
	p.Modifier, p.Targets, p.Options = nil, []ActionTarget{}, []string{}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return refuse("Action previews are unavailable for this character build.")
	}
	if reason := srd521.FastHandsReason(sheet, true); fast && reason != "" {
		return refuse(reason)
	}
	var build struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &build); err != nil {
		return fmt.Errorf("read the character: %w", err)
	}
	if srd521.GearAway(&build.Build, result.Clock) {
		return refuse("In the shape of an animal you have no hands for that.")
	}
	var tools *srd521.CheckGear
	if task.Tools {
		gear, reason, err := checkGear(ctx, database, campaign, pc, result.Clock, srd521.ThievesToolsName)
		if err != nil {
			return err
		}
		if reason != "" {
			return refuse(task.Label + " needs Thieves' Tools that you carry with you.")
		}
		tools = &gear
	}
	ruling, now := readSleight(pc.Stats, pc.CurrentLocationID, encounter, task.ID)
	if ruling == nil || !now {
		reason := "The storyteller has to say first what you work on and whether you can reach it."
		if task.ID == srd521.PickPocket && !slices.ContainsFunc(encounter.Foes(), func(a combat.EncounterActor) bool {
			return encounter.Living(a.ID) && encounter.InReach(pc.ID, a.ID, sleightReach)
		}) {
			reason = "No enemy is within 5 feet of you."
		}
		return refuse(reason)
	}
	if !ruling.Possible {
		return refuse(sleightRefusal(ruling.Why))
	}
	check := srd521.SleightCheck(tools)
	if check.Guidance, err = GuidanceCastID(ctx, database, campaign, pc.ID, check.Skill, result.Clock); err != nil {
		return err
	}
	if check.Enhanced, err = EnhanceAbilityCastID(ctx, database, campaign, pc.ID, check.Ability, result.Clock); err != nil {
		return err
	}
	actor := encounter.Active()
	conditions := actor.Conditions.Clone()
	check.Conditions, check.Roller, check.Sees, check.Raging = &conditions, actor.ID.String(), encounter.Sees, encounter.RageOf(actor.ID) != nil
	modifier, sources, err := srd521.CheckModifier(sheet, check)
	if err != nil {
		return refuse("Action previews are unavailable for this character build.")
	}
	s := &Sleight{Task: task, FastHands: fast, What: ruling.What, From: encounterActorName(encounter, ruling.From), DC: ruling.DC, Check: check}
	cost, what := srd521.ActionUtilize+"-action", s.What
	if fast {
		cost = "bonus-action"
		p.SourceIDs = append(p.SourceIDs, srd521.FastHandsSource)
	}
	if s.From != "" {
		what += ", from " + s.From
	}
	notes, by := srd521.RulingNotes(sheet, check)
	p.Modifier, p.Costs = &modifier, []ActionCost{{ResourceID: cost, Amount: 1}}
	p.Options = append([]string{task.Label + ": " + what + ". A Dexterity (Sleight of Hand) check against a DC that only the storyteller knows."}, notes...)
	if check.Guidance != "" {
		p.Options = append(p.Options, "Guidance: add 1d4 to this ability check.")
	}
	if check.Enhanced != "" {
		p.Options = append(p.Options, "Enhance Ability: Advantage on this check.")
	}
	p.SourceIDs = append(append(p.SourceIDs, sources...), by...)
	result.Sleight = s
	return nil
}

// sleightRefusal is the storyteller's reason why the character can't do it.
func sleightRefusal(why string) string {
	if why == "" {
		return "The storyteller says you can't do that now."
	}
	return "You can't do that now: " + strings.TrimRight(why, ".") + "."
}

// sleight asks the player what the character works on, and the storyteller whether it can
// and how hard it is.
func (b *sceneBuilder) sleight(id string) *SceneForm {
	task, _, ok := srd521.ParseSleight(id)
	if !ok || id != task.ID || !b.fighting() || b.enc.RollWindowOpen() != nil {
		// A failed check that waits for a choice is still about the last answer.
		return nil
	}
	read := func(stats []byte) (*SleightRuling, bool) {
		return readSleight(stats, b.pc.CurrentLocationID, b.enc, id)
	}
	last, _ := read(b.pc.Stats)
	form := &SceneForm{Title: task.Label}
	what := SceneField{ID: "what", Player: true, Kind: SceneText, Max: sleightWhatMax}
	possible := SceneField{ID: "possible", Kind: SceneOne, Options: yesNo()}
	dc := SceneField{ID: "dc", When: &SceneWhen{Field: "possible", Option: yes}, Kind: SceneNumber, Min: 1, Max: srd521.SleightDCMax,
		Label: "The DC of the Dexterity (Sleight of Hand) check. The player isn't told"}
	why := SceneField{ID: "why", When: &SceneWhen{Field: "possible", Option: no}, Label: "What stands in the way. The player reads it", Kind: SceneText, Max: storyTextMax}
	if last != nil {
		what.Value = []string{last.What}
		dc.Optional = true
		dc.Label += ". Leave it out for another try at the same thing"
	}
	switch id {
	case srd521.PickLock:
		what.Label = "The lock you pick, and what it is on"
		possible.Label = "Is it a lock that tools can pick, within the character's reach? No nonmagical means opens an Arcane Lock"
		form.Help = fmt.Sprintf("An ordinary lock has DC %d.", srd521.SleightDC)
	case srd521.DisarmTrap:
		what.Label = "The trap you disarm"
		possible.Label = "Is it a trap that tools can disarm, within the character's reach, and does the character know of it?"
		form.Help = fmt.Sprintf("An ordinary trap has DC %d.", srd521.SleightDC)
	default:
		from := SceneField{ID: "from", Player: true, Label: "Whose pocket", Kind: SceneOne}
		for _, foe := range b.enc.Foes() {
			if b.enc.Living(foe.ID) && b.enc.InReach(b.pc.ID, foe.ID, sleightReach) && !b.apart(foe.ID) {
				from.Options = append(from.Options, SceneOption{ID: foe.ID.String(), Label: foe.Name})
			}
		}
		if len(from.Options) == 0 {
			return nil
		}
		if last != nil {
			from.Value = []string{last.From.String()}
		}
		form.Fields = []SceneField{from}
		what.Label = "What you take"
		possible.Label = "Does the creature carry that where a hand can get at it?"
		form.Help = "The creature's Passive Perception is a fair DC. After the fight, give the character what it took."
	}
	form.Fields = append(form.Fields, what, possible, dc, why)
	return b.settle(form, SleightKey, "The GM ruled on "+strings.ToLower(task.Label[:1])+task.Label[1:]+".", func(stats []byte) bool {
		_, now := read(stats)
		return !now
	}, func(v SceneAnswers) (any, error) {
		r := SleightRuling{Profile: sleightProfile, Location: *b.pc.CurrentLocationID, Fight: b.enc.ID, Pose: ScenePose(b.pc.CurrentLocationID, b.enc), Task: id,
			What: strings.TrimSpace(v.one("what")), Possible: v.one("possible") == yes, Why: v.one("why")}
		if from := v.ids("from"); len(from) == 1 {
			r.From = from[0]
		}
		if !r.Possible {
			return r, nil
		}
		r.Why = ""
		if len(v["dc"]) > 0 {
			r.DC = v.number("dc")
		} else if last != nil && last.DC > 0 && last.What == r.What && last.From == r.From {
			r.DC = last.DC
		} else {
			return nil, errors.New("Give the DC of the check.")
		}
		return r, nil
	})
}
