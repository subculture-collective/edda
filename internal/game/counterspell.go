package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// counterspellProfile is the reserved trusted ruling that lets one NPC react
// to one caster's Cure Wounds self cast.
const counterspellProfile = "counterspell-isolated-v1"

// reactorUnclearReason names no creature and no spell: an unclear ruling must
// not disclose what a creature the player has not seen act can do.
const reactorUnclearReason = "A scene ruling about a known creature needs clarification before this cast."

// pendingCastReason holds every other action while a casting attempt waits.
const pendingCastReason = "A casting attempt is waiting for a Counterspell decision. Choose react or decline (web action menu, TUI /counterspell) first."

// CounterspellReactor is the server-only reactor eligible in this snapshot.
type CounterspellReactor struct {
	ID        uuid.UUID
	Name      string
	SaveDC    int
	Slots     int
	UpdatedAt time.Time
	// Revision fingerprints the exact ruling.
	Revision string
}

type counterspellFacts struct {
	Profile           string      `json:"profile"`
	Actors            []uuid.UUID `json:"actor_ids"`
	Location          uuid.UUID   `json:"location_id"`
	Hidden            *bool       `json:"hidden"`
	Distance          *int        `json:"distance_feet"`
	Sight             *bool       `json:"line_of_sight"`
	Cover             string      `json:"cover"`
	Prepared          *bool       `json:"prepared"`
	Somatic           *bool       `json:"somatic"`
	ReactionAvailable *bool       `json:"reaction_available"`
	Slots             *int        `json:"level_3_slots"`
	SaveDC            *int        `json:"save_dc"`
}

var counterspellKeys = []string{"profile", "actor_ids", "location_id", "hidden", "distance_feet", "line_of_sight", "cover", "prepared", "somatic", "reaction_available", "level_3_slots", "save_dc"}

// judgeReactor reads one ruling. clear is false when a fact is missing,
// unknown or impossible. eligible requires a visible caster within 60 feet and
// a clear path, and a prepared Counterspell with its Somatic component, an
// unspent Reaction and a level 3 slot. A hidden creature is never a reactor.
func judgeReactor(raw []byte, caster uuid.UUID, location uuid.UUID) (facts counterspellFacts, eligible, clear bool) {
	var hidden struct {
		Hidden *bool `json:"hidden"`
	}
	if json.Unmarshal(raw, &hidden) == nil && hidden.Hidden != nil && *hidden.Hidden {
		return facts, false, true
	}
	if !exactFields(raw, counterspellKeys...) || json.Unmarshal(raw, &facts) != nil || facts.Profile != counterspellProfile {
		return facts, false, false
	}
	space := combat.Space{DistanceFeet: facts.Distance, LineOfSight: facts.Sight, Cover: facts.Cover}
	if space.Validate() != nil || *facts.Slots < 0 || *facts.SaveDC < 1 || *facts.SaveDC > 30 {
		return facts, false, false
	}
	eligible = slices.Contains(facts.Actors, caster) && facts.Location == location && *facts.Sight && *facts.Distance <= srd521.CounterspellRangeFeet && facts.Cover != "total" && *facts.Prepared && *facts.Somatic && *facts.ReactionAvailable && *facts.Slots > 0
	return facts, eligible, true
}

// readCounterspellReactor returns the one eligible reactor among living,
// already encountered NPCs in the caster's scene. unclear reports a ruling
// that cannot be judged, or several reactors, whose order is not supported.
func readCounterspellReactor(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, lock bool) (reactor *CounterspellReactor, unclear bool, err error) {
	if pc.CurrentLocationID == nil {
		return nil, false, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n"
	}
	rows, err := database.Query(ctx, `SELECT n.id,n.name,n.updated_at,n.properties->'srd521_counterspell' FROM npcs n WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.alive AND n.hp>0 AND n.properties ? 'srd521_counterspell' AND EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved)) ORDER BY n.id`+locking, campaign.ID, *pc.CurrentLocationID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	eligibleCount := 0
	for rows.Next() {
		var candidate CounterspellReactor
		var raw []byte
		if err := rows.Scan(&candidate.ID, &candidate.Name, &candidate.UpdatedAt, &raw); err != nil {
			return nil, false, err
		}
		facts, eligible, clear := judgeReactor(raw, pc.ID, *pc.CurrentLocationID)
		unclear = unclear || !clear
		if !eligible {
			continue
		}
		eligibleCount++
		candidate.SaveDC, candidate.Slots = *facts.SaveDC, *facts.Slots
		candidate.Revision = fmt.Sprintf("%x", sha256.Sum256(raw))
		reactor = &candidate
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if unclear || eligibleCount > 1 {
		return nil, true, nil
	}
	return reactor, false, nil
}

// pendingCastGate holds the whole campaign while one casting attempt is
// suspended: only its caster's react or decline stays open. A caster at 0 HP
// holds nothing, so a cast it cannot finish never locks the campaign.
func pendingCastGate(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, kind string) (string, error) {
	// A decision is not held by the attempt of the caster who makes it.
	var deciding any
	if srd521.IsCounterspell(kind) {
		deciding = actor
	}
	var held bool
	if err := database.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_characters WHERE campaign_id=$1 AND status='active' AND hp>0 AND stats#>'{srd521,casting,pending_cast}' IS NOT NULL AND ($2::uuid IS NULL OR id<>$2))`, campaign, deciding).Scan(&held); err != nil {
		return "", err
	}
	if held {
		return pendingCastReason, nil
	}
	return "", nil
}

// PendingCastReason says why a free-text turn must wait: a casting attempt
// needs its Counterspell decision first. It returns "" when none is pending.
func PendingCastReason(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID) (string, error) {
	return pendingCastGate(ctx, database, campaignID, uuid.Nil, "")
}

// prepareCounterspell previews one decision on the saved attempt. The intent
// names the attempt, so a decision never applies to a later one. Declining
// stays open when the reactor is no longer eligible.
func prepareCounterspell(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	preview, err := prepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.SavingThrow, Ability: "constitution"}, true)
	if err != nil {
		return nil, err
	}
	preview.Intent = intent
	result := &StoredAction{Preview: preview, SelfName: pc.Name}
	if !preview.Available {
		return result, nil
	}
	preview.Available, preview.Modifier, preview.Targets, preview.Options = false, nil, []ActionTarget{}, []string{}
	preview.Reason = "No matching casting attempt is pending."
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || sheet.PendingCast == nil {
		return result, nil
	}
	pending := *sheet.PendingCast
	if intent.EntryID != pending.ID || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || pc.UserID != campaign.CreatedBy {
		return result, nil
	}
	reactor, _, err := readCounterspellReactor(ctx, database, campaign, pc, lock)
	if err != nil {
		return nil, err
	}
	if reactor != nil && reactor.ID.String() == pending.ReactorID {
		result.Counterspell = reactor
	}
	if result.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		result.Encounter, preview.Encounter = encounter, encounter.Public()
	}
	encoded, err := json.Marshal([]any{preview.ExpectedRevision, result.Counterspell, result.Clock, result.Encounter})
	if err != nil {
		return nil, err
	}
	preview.ExpectedRevision = fmt.Sprintf("counterspell-v1:%x", sha256.Sum256(encoded))
	preview.CostStatus = "fixture-only"
	preview.SourceIDs = []string{"srd-5.2.1:content/spells/counterspell", "srd-5.2.1:content/spells/cure-wounds"}
	if intent.Kind == srd521.CounterspellReact {
		if result.Counterspell == nil || pc.HP <= 0 {
			preview.Reason = "This reaction is not available. Decline to finish the casting attempt."
			return result, nil
		}
		preview.Options = []string{fmt.Sprintf("React: %s casts Counterspell. You make a Constitution saving throw. If it fails, Cure Wounds has no effect, your Magic action is wasted and your level 1 slot is not spent. If it succeeds, Cure Wounds resolves once.", pending.Reactor)}
	} else {
		preview.Options = []string{fmt.Sprintf("Decline: %s does not react. Cure Wounds resolves now: 2d8 + Wisdom healing and one level 1 slot.", pending.Reactor)}
		if pc.HP <= 0 {
			preview.Options = []string{"Close the casting attempt. You can no longer finish it: no healing and no slot spent."}
		}
	}
	preview.Available, preview.Reason = true, ""
	return result, nil
}
