package game

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// BanditDisclosureChoice is an exact owner-entered lookup, not a directory.
type BanditDisclosureChoice struct {
	ActorID    uuid.UUID `json:"actor_id"`
	LocationID uuid.UUID `json:"location_id"`
	Name       string    `json:"name"`
	Revision   string    `json:"revision"`
	Disclosed  bool      `json:"disclosed"`
	npc        uuid.UUID
	basis      string
}

type BanditDisclosureDeclaration struct {
	ActorID    uuid.UUID `json:"actor_id"`
	LocationID uuid.UUID `json:"location_id"`
	Name       string    `json:"name"`
	Revision   string    `json:"revision"`
}

func ValidBanditDisclosureName(name string) bool {
	if !utf8.ValidString(name) || name == "" || strings.TrimSpace(name) != name || utf8.RuneCountInString(name) > 80 {
		return false
	}
	letters := false
	for _, r := range name {
		if unicode.IsLetter(r) {
			letters = true
			continue
		}
		if !unicode.IsDigit(r) && !unicode.IsMark(r) && r != ' ' && r != '-' && r != '\'' && r != '’' {
			return false
		}
	}
	return letters
}

// ExperienceAwardedKey marks an NPC whose defeat already earned Experience
// Points, so a creature that recovers and falls again earns nothing more.
const ExperienceAwardedKey = "srd521_experience_awarded"

// effectMarks are what spells and fights leave on a living creature. They say
// what happened to it and not what it is, and a fight reads them from the
// creature, so one that carries them can still be brought into a fight.
var effectMarks = []string{"srd521_conditions", srd521.CursesKey, srd521.GeasKey, srd521.CharmAwareKey, srd521.MemoryKey, srd521.HPMaxReductionsKey, srd521.ResistancesKey, srd521.SpellImmunitiesKey, srd521.RegenerateKey, srd521.KnockOutKey,
	srd521.OilCoatingKey, srd521.HeartSightKey, srd521.ScareKey, srd521.InkKey, srd521.DivineAidKey, srd521.PalmKey, srd521.CreatureLongRestKey, srd521.TrainingKey, BefuddlementKey, BurningKey, MagicAuraKey, PrismaticKey, ExperienceAwardedKey, srd521.NightmareKey, srd521.PolymorphKey, srd521.HeldInspirationKey, srd521.WightZombieKey, srd521.SparedKey}

// ordinaryBanditNPCData accepts a creature Edda keeps no facts of its own about.
func ordinaryBanditNPCData(raw []byte) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return false
	}
	for k := range fields {
		if strings.HasPrefix(strings.ToLower(k), "srd521_") && !slices.Contains(effectMarks, k) {
			return false
		}
	}
	return true
}

func banditRulingBasis(c domain.Campaign, pc domain.PlayerCharacter, locRev string, npc uuid.UUID, npcRev, version string) string {
	return banditAdmissionDigest(c.ID, pc.ID, pc.UpdatedAt, *pc.CurrentLocationID, locRev, npc, npcRev, version)
}

func banditWitness(ctx context.Context, db statedb.DBTX, campaign, actor, location, npc uuid.UUID, basis, name string) (bool, error) {
	var exists bool
	err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM srd521_bandit_disclosures WHERE campaign_id=$1 AND actor_id=$2 AND location_id=$3 AND npc_id=$4 AND basis=$5 AND name=$6)`,
		campaign, actor, location, npc, basis, name).Scan(&exists)
	return exists, err
}

func ReadBanditDisclosure(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, name string, lock bool) (*BanditDisclosureChoice, error) {
	if !ValidBanditDisclosureName(name) || !banditRulingActor(c, pc) {
		return nil, nil
	}
	enc, err := ReadEncounter(ctx, db, c.ID)
	if err != nil || enc != nil && enc.Status == "active" {
		return nil, err
	}
	_, version, err := srd521.BanditRecord()
	if err != nil {
		return nil, err
	}
	maxHP, err := MaxRuledFoeHP()
	if err != nil {
		return nil, err
	}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF n,l"
	}
	rows, err := db.Query(ctx, `SELECT n.id,n.name,n.alive,n.hp,n.updated_at::text,n.properties,n.stats,l.updated_at::text
      FROM npcs n JOIN locations l ON l.id=n.location_id AND l.campaign_id=n.campaign_id
      WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.name=$3 ORDER BY n.id LIMIT 2`+suffix, c.ID, *pc.CurrentLocationID, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	var q BanditDisclosureChoice
	var alive bool
	var hp *int
	var props, stats []byte
	var npcRev, locRev string
	if err := rows.Scan(&q.npc, &q.Name, &alive, &hp, &npcRev, &props, &stats, &locRev); err != nil {
		return nil, err
	}
	if rows.Next() {
		return nil, nil
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if q.Name != name || !alive || hp != nil && (*hp < 1 || *hp > maxHP) || !eligibleBanditCandidate(props) || !ordinaryBanditNPCData(stats) {
		return nil, nil
	}
	q.ActorID, q.LocationID = pc.ID, *pc.CurrentLocationID
	q.basis = banditRulingBasis(c, pc, locRev, q.npc, npcRev, version)
	q.Revision = banditAdmissionDigest("disclose", q.basis, q.Name)
	q.Disclosed, err = banditWitness(ctx, db, c.ID, pc.ID, q.LocationID, q.npc, q.basis, q.Name)
	return &q, err
}

// RecordBanditDisclosure writes only the private exact witness. The caller
// appends the player-facing introduction in the same transaction on first write.
func RecordBanditDisclosure(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, q *BanditDisclosureChoice) (bool, error) {
	tag, err := db.Exec(ctx, `INSERT INTO srd521_bandit_disclosures(campaign_id,actor_id,location_id,npc_id,basis,name)
       VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, campaign, q.ActorID, q.LocationID, q.npc, q.basis, q.Name)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
