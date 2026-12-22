package game

import (
	"context"
	"crypto/sha256"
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
	"github.com/jackc/pgx/v5"
)

// wisdomSaveProfile is the reserved trusted ruling that states the Wisdom
// saving throw modifier of an NPC without a pinned stat block.
const wisdomSaveProfile = "wisdom-save-isolated-v1"

const (
	guardianOnlyReason       = "This is not supported for the isolated Spirit Guardians fixture."
	guardianUnavailable      = "Spirit Guardians is not available to this caster."
	guardianEncounterReason  = "Spirit Guardians needs your turn in an active encounter: only a movement step or the end of a turn forces its save, and Edda tracks those only there."
	guardianOverlapReason    = "A Spirit Guardians is already active in this encounter. The same spell's effects do not combine, and choosing between overlapping casts is not supported, so a second cast is unavailable until it ends."
	guardianIncludeSelfLabel = "Include yourself in the area"
	// sameMomentReason refuses an action that would need an ordering choice.
	sameMomentReason = "Another effect would resolve for %s at the same moment as its Spirit Guardians save. The player whose turn it is chooses that order, and no ordering choice is supported, so this action is unavailable."
)

// isSpiritGuardiansEntry reports a cast intent that names this spell.
func isSpiritGuardiansEntry(entry string) bool {
	return entry == srd521.SpiritGuardians || strings.HasPrefix(entry, srd521.SpiritGuardians+":")
}

// IsSpiritGuardiansCast reports the cast intent itself.
func IsSpiritGuardiansCast(intent ActionIntent) bool {
	return intent.Kind == srd521.SpellCast && intent.EntryID == srd521.SpiritGuardians
}

// spiritGuardiansBuild returns the stored isolated fixture build, or nil.
func spiritGuardiansBuild(stats []byte) *srd521.Build {
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) != nil || envelope.Build == nil || envelope.Build.Casting == nil || envelope.Build.Casting.SpiritGuardians == nil {
		return nil
	}
	return envelope.Build
}

// LiveSpiritGuardians returns the saved Spirit Guardians Concentration that is
// active at now, or nil.
func LiveSpiritGuardians(stats []byte, now int) *srd521.Concentration {
	build := spiritGuardiansBuild(stats)
	if build == nil {
		return nil
	}
	c := build.Casting.Concentration
	if c == nil || c.Spell != srd521.SpiritGuardians || !c.SpiritGuardians.Valid() || now < c.StartedAt || now >= c.ExpiresAt {
		return nil
	}
	return c
}

// RefreshEmanation makes an active encounter's Emanation match its player's
// saved Concentration at now: it ends with that Concentration and its
// duration. Recording membership here is never an entry, so a new scene
// ruling or a new encounter forces no save. Unknown spatial facts keep the
// previous record, and the actions that need membership fail closed.
func RefreshEmanation(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, encounter *combat.Encounter, now int) error {
	if encounter == nil || encounter.Status != "active" {
		return nil
	}
	index := slices.IndexFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.Player })
	if index < 0 {
		return nil
	}
	caster := encounter.Actors[index].ID
	var stats []byte
	if err := database.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, caster, campaign).Scan(&stats); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	live := LiveSpiritGuardians(stats, now)
	if live == nil {
		encounter.Emanation = nil
		return nil
	}
	if encounter.Emanation == nil || encounter.Emanation.CastID != live.ID {
		emanation, err := combat.NewEmanation(caster, live)
		if err != nil {
			return err
		}
		encounter.Emanation = emanation
	}
	// An error here means the facts are unknown; every movement and turn end
	// validates them again before it commits.
	_, _ = encounter.SyncEmanationMembership()
	return nil
}

// EmanationSaved reads which creatures already saved against the cast on the
// turn in progress.
func EmanationSaved(ctx context.Context, database statedb.DBTX, castID string, turn srd521.TurnIdentity) (map[srd521.EmanationSaveKey]bool, error) {
	id, err := uuid.Parse(castID)
	if err != nil {
		return nil, err
	}
	rows, err := database.Query(ctx, `SELECT creature_id FROM emanation_saves WHERE cast_id=$1 AND encounter_id=$2::uuid AND turn_sequence=$3 ORDER BY creature_id`, id, turn.EncounterID, turn.Sequence)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	saved := map[srd521.EmanationSaveKey]bool{}
	for rows.Next() {
		var creature uuid.UUID
		if err := rows.Scan(&creature); err != nil {
			return nil, err
		}
		saved[srd521.EmanationSaveKey{CastID: castID, CreatureID: creature.String(), Turn: turn}] = true
	}
	return saved, rows.Err()
}

// NPCWisdomSave is an NPC's trusted Wisdom saving throw modifier for a save
// against damageType: from its pinned stat block, or from an exact reserved
// ruling when it has none. It is server-only. A pinned block that changes the
// damage taken needs adjudication.
func NPCWisdomSave(target, ruling []byte, damageType string) (int, error) {
	unknown := fmt.Errorf("its Wisdom saving throw modifier is unknown")
	var facts struct {
		Profile string                `json:"profile"`
		Bandit  *srd521.BanditProfile `json:"bandit"`
		Beast   *srd521.BeastProfile  `json:"beast"`
	}
	if len(target) > 0 && json.Unmarshal(target, &facts) != nil {
		return 0, unknown
	}
	var block *srd521.Monster
	switch facts.Profile {
	case "bandit-v1":
		if facts.Bandit == nil {
			return 0, unknown
		}
		m, _, err := facts.Bandit.Record()
		if err != nil {
			return 0, unknown
		}
		block = &m
	case "wolf-v1", "brown-bear-v1":
		if facts.Beast == nil {
			return 0, unknown
		}
		m, err := facts.Beast.Pinned()
		if err != nil {
			return 0, unknown
		}
		block = &m
	case srd521.FoeProfile:
		// A ruling written for a roster foe still answers; without one its
		// stat block does.
		if len(ruling) == 0 {
			_, m, err := RosterFoe(target)
			if err != nil {
				return 0, unknown
			}
			block = m
		}
	}
	if block != nil {
		for _, kinds := range [][]string{block.Resistances, block.Immunities, block.Vulnerabilities} {
			if slices.ContainsFunc(kinds, func(kind string) bool { return strings.EqualFold(kind, damageType) }) {
				return 0, fmt.Errorf("its stat block changes %s damage, which needs adjudication", damageType)
			}
		}
		wisdom, ok := block.Abilities["wis"]
		if !ok {
			return 0, unknown
		}
		return wisdom.Save, nil
	}
	var stated struct {
		Profile  string `json:"profile"`
		Modifier *int   `json:"modifier"`
	}
	if !exactFields(ruling, "profile", "modifier") || json.Unmarshal(ruling, &stated) != nil || stated.Profile != wisdomSaveProfile || stated.Modifier == nil || *stated.Modifier < -5 || *stated.Modifier > 30 {
		return 0, unknown
	}
	return *stated.Modifier, nil
}

// prepareSpiritGuardians checks the isolated caster, the slot and its bound
// operands. The encounter, turn, designation list and overlap are judged
// afterwards by applySpiritGuardiansCast. Nothing here rolls.
func prepareSpiritGuardians(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	preview, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	preview.Intent = intent
	result := &StoredAction{Preview: preview, SelfName: pc.Name}
	if !preview.Available {
		return result, nil
	}
	preview.Available, preview.Modifier, preview.Options = false, nil, []string{}
	preview.Reason = guardianUnavailable
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !srd521.IsSpiritGuardiansFixture(sheet) || pc.UserID != campaign.CreatedBy {
		return result, nil
	}
	switch {
	case intent.EntryID == srd521.SpiritGuardiansIncludeCaster:
		preview.Reason = srd521.SpiritGuardiansCasterReason
		return result, nil
	case intent.EntryID != srd521.SpiritGuardians || intent.Ability != "" || intent.Skill != "":
		preview.Reason = guardianOnlyReason
		return result, nil
	}
	build := spiritGuardiansBuild(pc.Stats)
	if reason := srd521.SpiritGuardiansCastReason(build, sheet, intent.SlotLevel); reason != "" {
		preview.Reason = reason
		return result, nil
	}
	if result.Targets, err = readMartialTargets(ctx, database, campaign, pc, lock); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal([]any{preview.ExpectedRevision, result.Targets})
	if err != nil {
		return nil, err
	}
	preview.ExpectedRevision = fmt.Sprintf("spirit-guardians-v1:%x", sha256.Sum256(encoded))
	damageType, err := srd521.SpiritGuardiansDamageType(build.Casting.SpiritGuardians.Alignment)
	if err != nil {
		return nil, err
	}
	effect := srd521.SpiritGuardiansEffect{SlotLevel: intent.SlotLevel}
	preview.CostStatus = "fixture-only"
	preview.Options = []string{fmt.Sprintf("Spirit Guardians; Magic action; one level %d slot; range Self; concentration up to 10 minutes, replacing your current concentration. A 15-foot Emanation moves with you. A creature you do not designate now makes a DC %d Wisdom save when the Emanation reaches it, when it enters, or when it ends its turn inside, at most once per turn: %dd8 %s damage, or half on a success. Its Speed is halved while inside. The cast itself forces no save. Designate unaffected creatures now; the choice cannot change later. Only creatures you already know can be named.", intent.SlotLevel, build.Casting.SpiritGuardians.SaveDC, effect.DamageDice(), damageType)}
	preview.Costs = []ActionCost{{ResourceID: fmt.Sprintf("spell-slot-%d", intent.SlotLevel), Amount: 1}, {ResourceID: "magic-action", Amount: 1}}
	preview.SourceIDs = []string{"srd-5.2.1:content/spells/spirit-guardians", "srd-5.2.1:content/rules-glossary/emanation", "srd-5.2.1:content/rules-glossary/concentration", "srd-5.2.1:content/cleric/spellcasting"}
	preview.Available, preview.Reason = true, ""
	return result, nil
}

// applySpiritGuardiansCast offers the designation choice: only the creatures
// the encounter already shows its player, so the list reveals no hidden one.
// The caster is listed unavailable with the reason it cannot be included.
func applySpiritGuardiansCast(pc domain.PlayerCharacter, result *StoredAction, encounter *combat.Encounter) {
	p := result.Preview
	candidates := result.Targets
	result.Targets, p.Targets = nil, []ActionTarget{}
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	if encounter == nil || encounter.Status != "active" {
		unavailable(guardianEncounterReason)
		return
	}
	if encounter.Emanation != nil {
		unavailable(guardianOverlapReason)
		return
	}
	if encounter.Space == nil {
		unavailable("Clarify the exact distance, line of sight and cover before casting.")
		return
	}
	if err := encounter.Space.Validate(); err != nil {
		unavailable("Clarify the exact distance, line of sight and cover before casting.")
		return
	}
	for _, target := range candidates {
		if !slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return !a.Player && !a.Ally && a.ID == target.ID }) {
			continue
		}
		target.Space = *encounter.Space
		result.Targets = append(result.Targets, target)
		p.Targets = append(p.Targets, ActionTarget{ID: target.ID, Label: target.Name + " (known creature)", DistanceFeet: target.Space.DistanceFeet})
	}
	if len(result.Targets) == 0 {
		unavailable("The encounter's other creature is unavailable; clarify scene membership.")
		return
	}
	p.Targets = append(p.Targets, ActionTarget{ID: pc.ID, Label: guardianIncludeSelfLabel, UnavailableReason: srd521.SpiritGuardiansCasterReason})
}

// Designations validates the explicit choice against this preparation: any
// number of distinct offered creatures, including none. It returns their names
// in order.
func (s *StoredAction) Designations(selected []uuid.UUID) ([]string, bool) {
	names := make([]string, 0, len(selected))
	for i, id := range selected {
		index := slices.IndexFunc(s.Targets, func(t MartialTarget) bool { return t.ID == id })
		if index < 0 || slices.Contains(selected[:i], id) {
			return nil, false
		}
		names = append(names, s.Targets[index].Name)
	}
	return names, true
}

// forecastCarriedEmanation covers starting an encounter while the caster still
// holds Spirit Guardians. Initiative is not rolled yet, so the creature's
// turn may come first and force a save: its facts must be known now.
func forecastCarriedEmanation(preview *ActionPreview, stats []byte, targets []MartialTarget, now int) {
	live := LiveSpiritGuardians(stats, now)
	if live == nil {
		return
	}
	effect := live.SpiritGuardians
	preview.Options = append(preview.Options, "Your Spirit Guardians is still active. Starting inside it is not an entry; if the other creature acts first, entering it or ending that turn inside it forces its save.")
	preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/spells/spirit-guardians")
	for _, target := range targets {
		if slices.Contains(effect.UnaffectedIDs, target.ID.String()) {
			continue
		}
		if target.Space.Validate() != nil || !target.wisdomSaveKnown(effect.DamageType) {
			preview.Available = false
			preview.Reason = fmt.Sprintf("Your Spirit Guardians would affect %s, but its position or Wisdom saving throw facts need clarification. Ending your concentration stays available.", target.Name)
			return
		}
	}
}

// emanationForecast adds to a movement or turn-ending preview the saves the
// action will force and the halved movement, without rolling. after is a
// detached copy that has already made the previewed movement; wasInside lists
// who was inside before it.
type emanationForecast struct {
	database statedb.DBTX
	members  []MartialTarget
	preview  *ActionPreview
}

func (f emanationForecast) name(encounter *combat.Encounter, id uuid.UUID) string {
	for _, a := range encounter.Actors {
		if a.ID == id {
			return a.Name
		}
	}
	return "the creature"
}

// save appends one forced save, or reports that none is: the creature already
// saved this turn. It returns whether a save is forced. Unknown facts make the
// whole action unavailable.
func (f emanationForecast) save(ctx context.Context, encounter *combat.Encounter, creature uuid.UUID, lead string) (bool, error) {
	m := encounter.Emanation
	saved, err := EmanationSaved(ctx, f.database, m.CastID, encounter.TurnIdentity())
	if err != nil {
		return false, err
	}
	name := f.name(encounter, creature)
	if saved[srd521.EmanationSaveKey{CastID: m.CastID, CreatureID: creature.String(), Turn: encounter.TurnIdentity()}] {
		f.preview.Options = append(f.preview.Options, fmt.Sprintf("%s already made this turn's Spirit Guardians save; no other is forced this turn.", name))
		return false, nil
	}
	index := slices.IndexFunc(f.members, func(t MartialTarget) bool { return t.ID == creature })
	if index < 0 || !f.members[index].wisdomSaveKnown(m.DamageType) {
		f.preview.Available = false
		f.preview.Reason = fmt.Sprintf("This would force %s to make a Spirit Guardians save, but its Wisdom saving throw facts need clarification. Ending your concentration stays available.", name)
		return false, nil
	}
	f.preview.Options = append(f.preview.Options, fmt.Sprintf("%s %s: one DC %d Wisdom saving throw; %dd8 %s damage, or half on a success. The preview rolls nothing.", name, lead, m.SaveDC, m.DamageDice, m.DamageType))
	f.preview.SourceIDs = append(f.preview.SourceIDs, "srd-5.2.1:content/spells/spirit-guardians")
	return true, nil
}

// speed notes the halved movement the creature has in the space it is in.
func (f emanationForecast) speed(encounter *combat.Encounter) error {
	creature := encounter.Active()
	halved, err := encounter.Halved(creature.ID)
	if err != nil || !halved {
		return err
	}
	left, err := encounter.MovementLeft()
	if err != nil {
		return err
	}
	f.preview.Options = append(f.preview.Options, fmt.Sprintf("Inside the Emanation, %s has Speed %d (base %d, unchanged) with %d feet of movement left this turn. %s", creature.Name, srd521.HalvedSpeed(encounter.BaseSpeed()), encounter.BaseSpeed(), max(0, left), srd521.SwitchingSpeedAdaptation))
	f.preview.SourceIDs = append(f.preview.SourceIDs, srd521.SwitchingSpeedAdaptationSource)
	return nil
}

// casterStep previews the player's own movement: the Emanation moves with it,
// and a creature it newly reaches saves.
func (f emanationForecast) casterStep(ctx context.Context, encounter *combat.Encounter, intent ActionIntent) error {
	if encounter.Emanation == nil {
		return nil
	}
	if _, err := encounter.EmanationMembers(); err != nil {
		f.preview.Available, f.preview.Reason = false, "Clarify the exact distance, line of sight and cover before moving."
		return nil
	}
	after := forecastCopy(encounter)
	// A refused step is reported by the ordinary movement check.
	if after.Spend(after.Active().ID, intent.Kind) != nil {
		return nil
	}
	entered, err := after.SyncEmanationMembership()
	if err != nil {
		return err
	}
	f.preview.Options = append(f.preview.Options, "Spirit Guardians moves with you and never changes your own Speed.")
	for _, id := range entered {
		if _, err := f.save(ctx, after, id, "is reached by the Emanation with this step"); err != nil {
			return err
		}
	}
	return nil
}

// creatureTurn previews the rest of the other creature's turn, from turn: a
// detached copy at the start of that turn, or at a pending reaction. move
// performs the movement the turn will make.
func (f emanationForecast) creatureTurn(ctx context.Context, turn *combat.Encounter, move func(*combat.Encounter) error) error {
	if turn.Emanation == nil || turn.Active().Player {
		return nil
	}
	creature := turn.Active().ID
	if !turn.Affects(creature) {
		return nil
	}
	before, err := turn.InsideEmanation(creature)
	if err != nil {
		f.preview.Available, f.preview.Reason = false, "Clarify the exact distance, line of sight and cover before this turn ends."
		return nil
	}
	if before {
		if err := f.speed(turn); err != nil {
			return err
		}
	}
	if _, err := turn.SyncEmanationMembership(); err != nil {
		return err
	}
	if err := move(turn); err != nil {
		return err
	}
	entered, err := turn.SyncEmanationMembership()
	if err != nil {
		return err
	}
	if slices.Contains(entered, creature) {
		if err := f.speed(turn); err != nil {
			return err
		}
		forced, err := f.save(ctx, turn, creature, "enters the Emanation on this turn")
		if forced {
			f.preview.Options = append(f.preview.Options, "That entry is its one save this turn: ending the turn inside forces no second one.")
		}
		return err
	}
	inside, err := turn.InsideEmanation(creature)
	if err != nil || !inside {
		return err
	}
	forced, err := f.save(ctx, turn, creature, "ends this turn inside the Emanation")
	if err != nil || !forced {
		return err
	}
	f.preview.Options = append(f.preview.Options, "If your concentration ends first, this save is not forced.")
	for _, event := range turn.PendingAtTurnEnd(creature) {
		if event.DueRound == turn.Round && event.DueTurn == turn.Turn {
			f.preview.Available, f.preview.Reason = false, fmt.Sprintf(sameMomentReason, turn.Active().Name)
		}
	}
	return nil
}

// forecastCopy detaches everything a previewed movement changes.
func forecastCopy(encounter *combat.Encounter) *combat.Encounter {
	c := *encounter
	c.Actors = slices.Clone(encounter.Actors)
	c.Emanation = encounter.Emanation.Clone()
	if encounter.Reaction != nil {
		reaction := *encounter.Reaction
		c.Reaction = &reaction
	}
	if encounter.Space != nil {
		space := *encounter.Space
		c.Space = &space
	}
	return &c
}

// npcMovement makes the walking an NPC's whole turn will make, as resolution
// does: a Bandit or Beast approach, then a configured withdrawal step.
func npcMovement(turn *combat.Encounter) error {
	switch {
	case turn.Bandit != nil:
		if _, _, err := turn.BanditTurn(); err != nil {
			return err
		}
	case turn.Beast != nil:
		if _, _, err := turn.Approach(5); err != nil {
			return err
		}
	}
	return nil
}

// withdrawal is the one step left after a pending opportunity attack. A step
// the facts or the remaining movement refuse leaves the creature where it is.
func withdrawal(turn *combat.Encounter) error {
	_ = turn.Spend(turn.Active().ID, combat.EncounterRetreat)
	return nil
}

// wisdomSaveKnown reports a creature whose Spirit Guardians save can resolve.
func (t MartialTarget) wisdomSaveKnown(damageType string) bool {
	_, err := NPCWisdomSave(t.targetFacts, t.wisdomRuling, damageType)
	return err == nil
}
