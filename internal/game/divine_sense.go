package game

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const (
	// SceneDivineSense is the subject of what a Paladin's Divine Sense finds.
	SceneDivineSense = "divine-sense"
	// DivineSenseKey holds the storyteller's answer until the Paladin looks.
	DivineSenseKey     = "srd521_divine_sense"
	divineSenseProfile = "divine-sense-v1"
	divineSenseTextMax = 400
)

// DivineSenseRuling is what the storyteller said there is to sense within 60 feet. In a
// fight Edda knows the creatures itself, so Beings stays empty.
type DivineSenseRuling struct {
	Profile  string    `json:"profile"`
	Location uuid.UUID `json:"location_id"`
	Pose     string    `json:"pose"`
	Beings   string    `json:"beings"`
	Hallowed string    `json:"hallowed"`
}

// sensePose is the scene that an answer about Divine Sense is for: this fight, or the place
// outside one. The foes' steps don't change what is consecrated.
func sensePose(location *uuid.UUID, enc *combat.Encounter) string {
	if enc != nil && enc.Status == "active" {
		return "fight/" + enc.ID.String()
	}
	return companyPose(location, enc)
}

// readDivineSense is the storyteller's answer for this scene, or nil.
func readDivineSense(stats []byte, location *uuid.UUID, enc *combat.Encounter) *DivineSenseRuling {
	var stored map[string]json.RawMessage
	r := &DivineSenseRuling{}
	if location == nil || json.Unmarshal(stats, &stored) != nil || !exactFields(stored[DivineSenseKey], "profile", "location_id", "pose", "beings", "hallowed") || json.Unmarshal(stored[DivineSenseKey], r) != nil {
		return nil
	}
	if r.Profile != divineSenseProfile || r.Location != *location || r.Pose != sensePose(location, enc) {
		return nil
	}
	return r
}

// prepareDivineSense previews opening a Paladin's awareness, or looking again while it lasts.
// In a fight Edda knows which creatures are Celestials, Fiends or Undead; outside one the
// storyteller has to say it first.
func prepareDivineSense(pc domain.PlayerCharacter, intent ActionIntent, scene *combat.Encounter, result *StoredAction) {
	p := result.Preview
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Channel Divinity needs a Cleric or Paladin.")
		return
	}
	srd521.BindChannel(nil, sheet, intent.EntryID)
	if reason := srd521.ChannelUnavailableReason(sheet, intent.EntryID); reason != "" {
		unavailable(reason)
		return
	}
	until, live := srd521.DivineSenseUntil(envelope.Build, result.Clock)
	again := intent.EntryID == srd521.DivineSenseLook
	actor := scene.Active()
	switch {
	case !actor.Player:
		unavailable("Channel Divinity needs your active encounter turn.")
		return
	case actor.IsIncapacitated():
		unavailable("You can't use Divine Sense while you are Incapacitated.")
		return
	case again && !live:
		unavailable("Your Divine Sense has ended. Open it again with a Channel Divinity use.")
		return
	case !again && !scene.Budget.BonusAction:
		unavailable("Your Bonus Action is already spent this turn.")
		return
	}
	p.Modifier, p.Targets, p.Costs = nil, []ActionTarget{}, []ActionCost{}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:character/feature/paladin/channel-divinity", "srd-5.2.1:character/feature/paladin/divine-sense"}
	if again {
		p.Options = []string{"Look again with your Divine Sense at no cost. It lasts " + srd521.TimeLeft(until-result.Clock) + " longer."}
	} else {
		uses, maximum := resourceOf(sheet, srd521.FeatureChannelDivinity)
		p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: sheet.ResourceID(srd521.FeatureChannelDivinity), Amount: 1}}
		p.Options = []string{fmt.Sprintf("Spend your Bonus Action and 1 of %d Channel Divinity uses (%d of %d remain). For 10 minutes, or until you are Incapacitated, you know where each Celestial, Fiend and Undead within 60 feet is and which of them it is, and you detect any place or object there that has been consecrated or desecrated. While it lasts, look again at no cost.", uses, uses-1, maximum)}
		if live {
			p.Options = append(p.Options, "Your Divine Sense lasts "+srd521.TimeLeft(until-result.Clock)+" longer: looking again would cost nothing.")
		}
	}
	// A result.Encounter is the fight, or the last one.
	result.DivineSense = readDivineSense(pc.Stats, pc.CurrentLocationID, result.Encounter)
	if result.DivineSense == nil {
		if scene.Gathered() {
			unavailable("The storyteller has to say first what there is to sense within 60 feet.")
			return
		}
		p.Options = append(p.Options, "Nobody has said yet whether a place or an object here is consecrated or desecrated. Ask the storyteller first, or look again later.")
	}
	p.Available, p.Reason = true, ""
}

// divineSense asks the storyteller what a Paladin's awareness finds.
func (b *sceneBuilder) divineSense() *SceneForm {
	form := &SceneForm{Title: "What your Divine Sense finds", Help: "Say only what is within 60 feet of the character. Walls and doors don't hide it. Leave a question out when there is nothing."}
	if !b.fighting() {
		form.Fields = []SceneField{{ID: "beings", Optional: true, Kind: SceneText, Max: divineSenseTextMax,
			Label: "Each Celestial, Fiend and Undead: where it is, and which of the three it is. The player reads it"}}
	}
	form.Fields = append(form.Fields, SceneField{ID: "hallowed", Optional: true, Kind: SceneText, Max: divineSenseTextMax,
		Label: "Each place and object that has been consecrated or desecrated, as with Hallow, and where it is. The player reads it"})
	form = b.settle(form, DivineSenseKey, "The GM ruled on what Divine Sense finds.", func(stats []byte) bool {
		return readDivineSense(stats, b.pc.CurrentLocationID, b.enc) == nil
	}, func(v SceneAnswers) (any, error) {
		return DivineSenseRuling{Profile: divineSenseProfile, Location: *b.pc.CurrentLocationID, Pose: sensePose(b.pc.CurrentLocationID, b.enc),
			Beings: strings.TrimSpace(v.one("beings")), Hallowed: strings.TrimSpace(v.one("hallowed"))}, nil
	})
	// In a fight the creatures are known without an answer.
	form.Needed = form.Needed && !b.fighting()
	return form
}

// divineSenseLine tells the storyteller of a live Divine Sense, which goes on finding
// whatever comes near.
func divineSenseLine(b *srd521.Build, now int) string {
	until, live := srd521.DivineSenseUntil(b, now)
	if !live {
		return ""
	}
	return "senses every Celestial, Fiend and Undead within 60 feet and any consecrated or desecrated place or object there (Divine Sense, " + srd521.TimeLeft(until-now) +
		" left): when one is near or comes near, say where it is and which of the three it is, even behind a wall or in disguise"
}

// DivineSenseFinds joins what a fight's own facts say with the storyteller's answer.
func DivineSenseFinds(known []string, r *DivineSenseRuling) string {
	found := slices.Clone(known)
	if r != nil && r.Beings != "" {
		found = append(found, strings.TrimRight(r.Beings, "."))
	}
	beings := "no Celestial, Fiend or Undead is within 60 feet"
	if len(found) > 0 {
		beings = "you sense " + strings.Join(found, "; ")
	}
	switch {
	case r == nil:
		return beings + ". Whether a place or an object here is consecrated or desecrated, the storyteller hasn't said; look again at no cost after it has."
	case r.Hallowed == "":
		return beings + ". Nothing here has been consecrated or desecrated."
	}
	return beings + ". Consecrated or desecrated: " + strings.TrimRight(r.Hallowed, ".") + "."
}
