package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// Outside a fight, the class features below work as they do on the character's own turn in
// one: the same preparation and the same resolution read a combat.Gathering of the character
// and whoever the storyteller says is with it. No campaign time passes, and the cost of an
// action or a Bonus Action is shown as it is for Bardic Inspiration.

// gathersWithin says whether a class feature works outside a fight and, for one that reaches
// other creatures, within how many feet and whether the character has to see them.
func gathersWithin(intent ActionIntent) (feet int, sight, ok bool) {
	switch intent.Kind {
	case combat.EncounterSecondWind, combat.EncounterWholeness, combat.EncounterHolyNimbus, combat.EncounterDragonWings, combat.EncounterInnateSorcery:
		return 0, false, true
	case combat.EncounterLayOnHands:
		return srd521.LayOnHandsTouchFeet, false, true
	case combat.EncounterLandsAid:
		return srd521.LandsAidFeet, false, true
	case combat.EncounterChannelDivinity:
		mode, _ := srd521.SparkMode(intent.EntryID)
		switch base := srd521.ChannelEntryBase(intent.EntryID); {
		case base == srd521.ChannelDivineSense, intent.EntryID == srd521.SacredWeaponEnd:
			return 0, false, true
		case base == srd521.ChannelPreserve, base == srd521.ChannelDivineSpark && mode == srd521.SparkHeal:
			feet, sight = channelSightFeet(intent.EntryID)
			return feet, sight, true
		}
	}
	return 0, false, false
}

// fightOnly is why a class feature can't be used outside a fight, or "" for an action that
// has no reason of its own.
func fightOnly(intent ActionIntent) string {
	what := ""
	switch intent.Kind {
	case combat.EncounterRage:
		what = "Rage"
	case combat.EncounterPresence:
		what = "Intimidating Presence"
	case combat.EncounterNaturesVeil:
		what = "Nature's Veil"
	case combat.EncounterSanctuary, combat.EncounterSanctuaryMove:
		what = "Nature's Sanctuary"
	case combat.EncounterChannelDivinity:
		switch srd521.ChannelEntryBase(intent.EntryID) {
		case srd521.ChannelDivineSpark:
			what = "Divine Spark's damage"
		case srd521.ChannelTurnUndead:
			what = "Turn Undead"
		case srd521.ChannelAbjureFoes:
			what = "Abjure Foes"
		case srd521.ChannelSacredWeapon:
			what = "Imbuing a Sacred Weapon"
		}
	}
	if what == "" {
		return ""
	}
	return what + " works only in a fight."
}

// Companion is the prepared creature or character that the player's class feature reaches
// outside a fight, or nil.
func (s *StoredAction) Companion(id uuid.UUID) *CohortTarget {
	if i := slices.IndexFunc(s.Company, func(t CohortTarget) bool { return t.ID == id }); i >= 0 {
		return &s.Company[i]
	}
	return nil
}

// Scene is where a class feature acts: the fight, or the Gathering outside one.
func (s *StoredAction) Scene() *combat.Encounter {
	if s.Gathering != nil {
		return s.Gathering
	}
	return s.Encounter
}

// gather prepares the Gathering in which a class feature or a healing potion acts outside a
// fight, with every companion within reach.
func gather(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, feet int, sight bool, result *StoredAction, lock bool) error {
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil {
		return err
	}
	self := combat.EncounterActor{ID: pc.ID, Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Conditions: conditions}
	var company []combat.EncounterActor
	if feet > 0 {
		needs := cohortNeeds{rangeFeet: feet, visible: sight}
		characters, err := readCohortCharacters(ctx, database, campaign, pc, needs, lock)
		if err != nil {
			return err
		}
		creatures, err := readCohortCreatures(ctx, database, campaign, pc, needs, lock)
		if err != nil {
			return err
		}
		result.Company = append(characters, creatures...)
		properties, err := creatureProperties(ctx, database, campaign.ID, creatures)
		if err != nil {
			return err
		}
		for _, t := range result.Company {
			held := t.Raw
			if t.Kind == "creature" {
				held = properties[t.ID]
			}
			suffers, err := srd521.DecodeConditions(held)
			if err != nil {
				return err
			}
			distance, seen := t.Distance, true
			company = append(company, combat.EncounterActor{ID: t.ID, Name: t.Name, Ally: true, HP: t.HP, MaxHP: t.MaxHP, Conditions: suffers,
				Foe: &combat.FoeFacts{Space: &combat.Space{DistanceFeet: &distance, LineOfSight: &seen, Cover: "none"}}})
		}
	}
	result.Gathering = combat.Gathering(self, company, result.Clock)
	encoded, err := json.Marshal([]any{result.Preview.ExpectedRevision, result.Company, result.Gathering.Actors})
	if err != nil {
		return err
	}
	result.Preview.ExpectedRevision = fmt.Sprintf("gathering-v1:%x", sha256.Sum256(encoded))
	return nil
}

// creatureProperties are the saved properties of some creatures.
func creatureProperties(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, creatures []CohortTarget) (map[uuid.UUID][]byte, error) {
	if len(creatures) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, len(creatures))
	for i, t := range creatures {
		ids[i] = t.ID
	}
	rows, err := database.Query(ctx, `SELECT id,properties FROM npcs WHERE campaign_id=$1 AND id=ANY($2)`, campaign, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID][]byte{}
	for rows.Next() {
		var id uuid.UUID
		var properties []byte
		if err := rows.Scan(&id, &properties); err != nil {
			return nil, err
		}
		out[id] = properties
	}
	return out, rows.Err()
}

// prepareGathered previews a class feature outside a fight.
func prepareGathered(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction, lock bool) error {
	feet, sight, _ := gathersWithin(intent)
	if err := gather(ctx, database, campaign, pc, feet, sight, result, lock); err != nil {
		return err
	}
	p, scene := result.Preview, result.Gathering
	switch intent.Kind {
	case combat.EncounterSecondWind:
		prepareSecondWind(pc, intent, scene, p)
	case combat.EncounterWholeness:
		prepareWholeness(pc, intent, scene, p)
	case combat.EncounterLayOnHands:
		prepareLayOnHands(pc, intent, scene, p)
	case combat.EncounterHolyNimbus:
		prepareHolyNimbus(pc, intent, scene, result.Clock, p)
	case combat.EncounterDragonWings:
		prepareDragonWings(pc, intent, scene, result.Clock, p)
	case combat.EncounterInnateSorcery:
		prepareInnateSorcery(pc, intent, scene, result.Clock, p)
	case combat.EncounterLandsAid:
		prepareLandsAid(pc, intent, scene, p)
	case combat.EncounterChannelDivinity:
		return prepareChannel(ctx, database, campaign, pc, intent, scene, result, lock)
	}
	return nil
}
