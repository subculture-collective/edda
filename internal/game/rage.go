package game

import (
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

const rageSource = "srd-5.2.1:content/barbarian/rage"

// prepareRage previews entering or extending the isolated Barbarian's Rage
// with a Bonus Action on the player's encounter turn. It rolls nothing.
func prepareRage(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || !srd521.HasFeature(sheet, srd521.FeatureRage) || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Rage requires the isolated class feature Barbarian.")
		return
	}
	pounce, ok := srd521.ParsePounceEntry(intent.EntryID)
	if !ok || (pounce > 0 && !srd521.HasFeature(sheet, srd521.FeatureInstinctivePounce)) {
		unavailable("Instinctive Pounce requires the isolated level 7 Barbarian.")
		return
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("Rage requires your active encounter turn.")
		return
	}
	if !encounter.Budget.BonusAction {
		unavailable("Your Bonus Action is already spent this turn.")
		return
	}
	p.Modifier = nil
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
	p.SourceIDs = []string{rageSource}
	p.CostStatus = "fixture-only"
	if r := encounter.PlayerRage(); r != nil {
		if pounce > 0 {
			unavailable("Instinctive Pounce comes only with entering a Rage, not extending one.")
			return
		}
		if reason := r.ExtendReason(encounter.Round); reason != "" {
			unavailable(reason)
			return
		}
		p.Options = []string{fmt.Sprintf("Extend your Rage with a Bonus Action. It then lasts until the end of your next turn (round %d). No Rage use is spent.", encounter.Round+1)}
		return
	}
	if reason := srd521.RageEntryReason(envelope.Build, sheet); reason != "" {
		unavailable(reason)
		return
	}
	current, _ := srd521.RageUses(sheet)
	p.Costs = append(p.Costs, ActionCost{ResourceID: srd521.FeatureRage, Amount: 1})
	p.Options = []string{
		fmt.Sprintf("Enter a Rage with a Bonus Action and spend 1 of %d Rage uses. It lasts until the end of your next turn (round %d).", current, encounter.Round+1),
		"It continues when you make an attack roll or force a saving throw before then, or when you extend it with a Bonus Action on your next turn; otherwise it ends when that turn ends. It ends early if you have the Incapacitated condition, and it lasts at most 10 minutes.",
		fmt.Sprintf("While it lasts: Resistance to Bludgeoning, Piercing and Slashing damage, +%d Rage Damage on Strength Unarmed Strike hits, and Advantage on Strength checks and saving throws. A Short Rest regains one use; a Long Rest regains all.", srd521.RageDamage(sheet)),
	}
	if srd521.HasFeature(sheet, srd521.FeaturePersistentRage) {
		p.Options[0] = fmt.Sprintf("Enter a Rage with a Bonus Action and spend 1 of %d Rage uses. Persistent Rage: it lasts 10 minutes without being extended.", current)
		p.Options[1] = "It ends early only if you have the Unconscious condition."
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/barbarian/persistent-rage")
	}
	if pounce > 0 {
		turn := *encounter
		turn.Actors = append([]combat.EncounterActor(nil), encounter.Actors...)
		if err := turn.Pounce(pounce); err != nil {
			unavailable(err.Error())
			return
		}
		p.Options = append(p.Options, fmt.Sprintf("Instinctive Pounce: as part of this Bonus Action, move %d feet toward your foe (the distance becomes %d feet). It spends none of your movement.", pounce, *turn.Space.DistanceFeet))
		p.SourceIDs = append(p.SourceIDs, srd521.PounceSource)
	}
}
