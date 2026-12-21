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

type BanditAdmissionChoice struct {
	ID                    uuid.UUID `json:"id"`
	Name                  string    `json:"name"`
	Revision              string    `json:"revision"`
	Admitted              bool      `json:"admitted"`
	NeedsFreshAttestation bool      `json:"needs_fresh_attestation"`
	basis                 string
	hp                    int
}

type BanditAdmissionScene struct {
	ActorID    uuid.UUID               `json:"actor_id"`
	LocationID uuid.UUID               `json:"location_id"`
	Candidates []BanditAdmissionChoice `json:"candidates"`
}

type BanditAdmissionDeclaration struct {
	ActorID        uuid.UUID `json:"actor_id"`
	LocationID     uuid.UUID `json:"location_id"`
	NPCID          uuid.UUID `json:"npc_id"`
	Revision       string    `json:"revision"`
	Admit          *bool     `json:"admit"`
	FreshUninjured *bool     `json:"fresh_uninjured"`
	Distance       *int      `json:"distance_feet"`
	Visible        *bool     `json:"visible"`
	Cover          string    `json:"cover"`
	Obscurement    string    `json:"obscurement"`
	Light          string    `json:"light"`
	ClearGround    *bool     `json:"clear_ground_path"`
}

func (d BanditAdmissionDeclaration) Valid() bool {
	if d.ActorID == uuid.Nil || d.LocationID == uuid.Nil || d.NPCID == uuid.Nil || d.Revision == "" || d.Admit == nil {
		return false
	}
	if !*d.Admit {
		return d.FreshUninjured == nil && d.Distance == nil && d.Visible == nil && d.Cover == "" && d.Light == "" && d.Obscurement == "" && d.ClearGround == nil
	}
	return d.Distance != nil && *d.Distance >= 0 && *d.Distance <= 80 &&
		d.Visible != nil && *d.Visible && d.Obscurement == "none" && d.ClearGround != nil && *d.ClearGround &&
		slices.Contains([]string{"none", "half", "three-quarters"}, d.Cover) && slices.Contains([]string{"bright", "dim"}, d.Light)
}

type banditAdmission struct {
	joined                       *uuid.UUID
	fresh                        bool
	npc, location, revision      uuid.UUID
	basis, version, cover, light string
	distance                     int
	admitted                     bool
}

func readBanditAdmission(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, lock bool) (banditAdmission, error) {
	var a banditAdmission
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	err := db.QueryRow(ctx, "SELECT npc_id,location_id,revision,basis,bandit_version,cover,light,distance_feet,admitted,fresh_uninjured,joined_encounter_id FROM srd521_bandit_admissions WHERE campaign_id=$1 AND actor_id=$2"+suffix, campaign, actor).Scan(&a.npc, &a.location, &a.revision, &a.basis, &a.version, &a.cover, &a.light, &a.distance, &a.admitted, &a.fresh, &a.joined)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return a, err
}

func banditAdmissionDigest(values ...any) string {
	data, _ := json.Marshal(values)
	return fmt.Sprintf("bandit-admission-v1:%x", sha256.Sum256(data))
}

func banditRulingActor(c domain.Campaign, pc domain.PlayerCharacter) bool {
	if c.Status != domain.CampaignStatusActive || c.RulesVersion != domain.RulesVersionSRD521 || pc.Status != "active" || pc.HP <= 0 || pc.CurrentLocationID == nil {
		return false
	}
	var origin struct {
		Creation struct {
			Origin     string `json:"origin"`
			Background string `json:"background"`
		} `json:"srd521_creation"`
		Build srd521.Build `json:"srd521"`
	}
	if pc.Level != 1 || json.Unmarshal(pc.Stats, &origin) != nil || origin.Creation.Origin != "Human" ||
		!((origin.Creation.Background == "Soldier" && (origin.Build.Class == "fighter" || origin.Build.Class == "warlock")) || (origin.Creation.Background == "Acolyte" && origin.Build.Class == "cleric")) {
		return false
	}
	if _, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err != nil {
		return false
	}
	return true
}

func BanditAdmissionChoices(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, only uuid.UUID, lock bool) (*BanditAdmissionScene, error) {
	if !banditRulingActor(c, pc) {
		return nil, nil
	}
	enc, err := ReadEncounter(ctx, db, c.ID)
	if err != nil || (enc != nil && enc.Status == "active") {
		return nil, err
	}
	a, err := readBanditAdmission(ctx, db, c.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	return banditAdmissionChoices(ctx, db, c, pc, a, only, lock)
}

func banditAdmissionChoices(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, a banditAdmission, only uuid.UUID, lock bool) (*BanditAdmissionScene, error) {
	monster, version, err := srd521.BanditRecord()
	if err != nil {
		return nil, err
	}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF n,l"
	}
	rows, err := db.Query(ctx, `SELECT n.id,n.name,COALESCE(n.hp,0),n.updated_at::text,n.properties,n.stats,l.updated_at::text
       FROM npcs n JOIN locations l ON n.location_id=l.id AND n.campaign_id=l.campaign_id
       WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.alive AND (n.hp IS NULL OR n.hp BETWEEN 1 AND $4)
       AND ($3='00000000-0000-0000-0000-000000000000'::uuid OR n.id=$3)
       
       ORDER BY n.id`+suffix, c.ID, *pc.CurrentLocationID, only, monster.HP.Average)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &BanditAdmissionScene{ActorID: pc.ID, LocationID: *pc.CurrentLocationID, Candidates: []BanditAdmissionChoice{}}
	for rows.Next() {
		var q BanditAdmissionChoice
		var npcRev, locRev string
		var raw, stats []byte
		if err := rows.Scan(&q.ID, &q.Name, &q.hp, &npcRev, &raw, &stats, &locRev); err != nil {
			return nil, err
		}
		if !eligibleBanditCandidate(raw) || !ordinaryBanditNPCData(stats) {
			continue
		}
		q.NeedsFreshAttestation = q.hp == 0
		q.basis = banditRulingBasis(c, pc, locRev, q.ID, npcRev, version)
		q.Revision = banditAdmissionDigest(q.basis, a.revision)
		q.Admitted = a.admitted && a.npc == q.ID && a.location == out.LocationID && a.basis == q.basis && a.version == version && a.joined == nil && a.fresh == q.NeedsFreshAttestation
		out.Candidates = append(out.Candidates, q)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	qualified := out.Candidates[:0]
	for _, q := range out.Candidates {
		witnessed, err := banditWitness(ctx, db, c.ID, pc.ID, out.LocationID, q.ID, q.basis, q.Name)
		if err != nil {
			return nil, err
		}
		if witnessed {
			qualified = append(qualified, q)
		}
	}
	out.Candidates = qualified
	return out, nil
}

func eligibleBanditCandidate(raw []byte) bool {
	if !faithDisclosedCreature(raw) {
		return false
	}
	return ordinaryBanditNPCData(raw)
}

// SaveBanditAdmission requires the caller's campaign/actor lock and matching reviewed basis.
func SaveBanditAdmission(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, d BanditAdmissionDeclaration, q BanditAdmissionChoice) error {
	_, version, err := srd521.BanditRecord()
	if err != nil {
		return err
	}
	dist, cover, light := 0, "none", "bright"
	if *d.Admit {
		dist, cover, light = *d.Distance, d.Cover, d.Light
	}
	_, err = db.Exec(ctx, `INSERT INTO srd521_bandit_admissions(campaign_id,actor_id,location_id,npc_id,revision,basis,bandit_version,admitted,distance_feet,cover,light,fresh_uninjured)
      VALUES($1,$2,$3,$4,$5,$6,$7,$8, $9,$10,$11,$12)
      ON CONFLICT(campaign_id,actor_id) DO UPDATE SET location_id=EXCLUDED.location_id,npc_id=EXCLUDED.npc_id,
      revision=EXCLUDED.revision,basis=EXCLUDED.basis,bandit_version=EXCLUDED.bandit_version,admitted=EXCLUDED.admitted,
      distance_feet=EXCLUDED.distance_feet,cover=EXCLUDED.cover,light=EXCLUDED.light,
      fresh_uninjured=EXCLUDED.fresh_uninjured,joined_encounter_id=NULL`, campaign, d.ActorID, d.LocationID, d.NPCID, uuid.New(), q.basis, version, *d.Admit, dist, cover, light, *d.Admit && q.NeedsFreshAttestation)
	return err
}

// readAdmittedBandit keeps a pending ruling out of all readers except the
// explicit initiative path. Once joined, the saved encounter owns geometry
// and the exact profile; ordinary HP/condition writes do not orphan a foe.
func readAdmittedBandit(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, lock, start bool) ([]MartialTarget, error) {
	if pc.CurrentLocationID == nil {
		return nil, nil
	}
	a, err := readBanditAdmission(ctx, db, c.ID, pc.ID, lock)
	if err != nil || !a.admitted || a.location != *pc.CurrentLocationID {
		return nil, err
	}
	enc, err := ReadEncounter(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	bandit := &srd521.BanditProfile{Version: a.version, ActionID: "scimitar"}
	if _, _, err := bandit.Record(); err != nil {
		return nil, nil
	}
	if enc != nil && enc.Status == "active" {
		if start || a.joined == nil || *a.joined != enc.ID {
			return nil, nil
		}
		profile, _ := enc.FoeProfile(a.npc)
		if profile == nil || *profile != *bandit || !slices.ContainsFunc(enc.Actors, func(x combat.EncounterActor) bool { return x.Player && x.ID == pc.ID }) {
			return nil, nil
		}
		i := slices.IndexFunc(enc.Actors, func(x combat.EncounterActor) bool { return !x.Player && !x.Ally && x.ID == a.npc && x.HP > 0 })
		if i < 0 {
			return nil, nil
		}
		space := enc.SpaceOf(a.npc)
		if space == nil {
			return nil, nil
		}
		x := enc.Actors[i]
		return []MartialTarget{{ID: x.ID, Name: x.Name, HP: x.HP, Space: *space, Bandit: bandit}}, nil
	}
	if !start || a.joined != nil {
		return nil, nil
	}
	scene, err := banditAdmissionChoices(ctx, db, c, pc, a, a.npc, lock)
	if err != nil || scene == nil || len(scene.Candidates) != 1 || !scene.Candidates[0].Admitted {
		return nil, err
	}
	q := scene.Candidates[0]
	yes := true
	space := combat.Space{DistanceFeet: &a.distance, LineOfSight: &yes, Cover: a.cover, Light: a.light, Obscurement: "none", GroundPath: &yes, Revision: strings.TrimPrefix(banditAdmissionDigest(q.Revision, a.distance, a.cover, a.light), "bandit-admission-v1:")}
	hp := q.hp
	if q.NeedsFreshAttestation {
		monster, _, err := bandit.Record()
		if err != nil {
			return nil, err
		}
		hp = monster.HP.Average
	}
	return []MartialTarget{{ID: q.ID, Name: q.Name, HP: hp, Space: space, Bandit: bandit, BanditAdmission: &BanditAdmissionJoin{
		Actor: pc.ID, NPC: q.ID, Location: *pc.CurrentLocationID, Revision: a.revision, Basis: q.basis, Fresh: q.NeedsFreshAttestation, HP: hp,
	}}}, nil
}

// BanditAdmissionJoin never enters a public preview or encounter snapshot.
// It binds the exact selected, locked private ruling to native initiative.
type BanditAdmissionJoin struct {
	Actor, NPC, Location, Revision uuid.UUID
	Basis                          string
	Fresh                          bool
	HP                             int
}
