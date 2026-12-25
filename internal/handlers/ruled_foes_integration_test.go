//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// ruledDice rolls 18 on every d20 and the highest face on every other die.
type ruledDice struct{}

func (ruledDice) Intn(n int) int {
	if n == 20 {
		return 17
	}
	return n - 1
}

// ruledTable is a level 5 Fighter whose only creatures are the ones the test
// adds, ruled through the owner's private initiative ruling.
type ruledTable struct{ *featureTable }

func newRuledTable(t *testing.T) ruledTable {
	t.Helper()
	f := ruledTable{newResourceTable(t, "fighter", 5, 10)}
	f.exec(`DELETE FROM npcs WHERE id=$1`, f.target)
	return f
}

func (f ruledTable) rulings() *engine.Engine {
	f.t.Helper()
	e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(ruledDice{}))
	f.must(err)
	return e
}

func (f ruledTable) creature(name string) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	f.must(testPool.QueryRow(context.Background(), `INSERT INTO npcs(campaign_id,name,location_id) SELECT campaign_id,$2,current_location_id FROM player_characters WHERE id=$1 RETURNING id`, f.actor, name).Scan(&id))
	return id
}

func (f ruledTable) disclose(name string) {
	f.t.Helper()
	ctx := context.Background()
	e := f.rulings()
	q, err := e.PreviewBanditDisclosure(ctx, f.campaign, testUserID, f.actor, name)
	f.must(err)
	f.must(e.ConfirmBanditDisclosure(ctx, f.campaign, testUserID, game.BanditDisclosureDeclaration{ActorID: q.ActorID, LocationID: q.LocationID, Name: q.Name, Revision: q.Revision}))
}

func (f ruledTable) scene(slug string) *game.BanditAdmissionScene {
	f.t.Helper()
	scene, err := f.rulings().ListBanditAdmissions(context.Background(), f.campaign, testUserID, f.actor, slug)
	f.must(err)
	return scene
}

// declaration is an admission of npc as it is listed now.
func (f ruledTable) declaration(slug string, npc uuid.UUID, feet int, cover string) game.BanditAdmissionDeclaration {
	f.t.Helper()
	scene := f.scene(slug)
	i := slices.IndexFunc(scene.Candidates, func(q game.BanditAdmissionChoice) bool { return q.ID == npc })
	if i < 0 {
		f.t.Fatalf("%s is not offered as %s: %+v", npc, slug, scene.Candidates)
	}
	q := scene.Candidates[i]
	yes := true
	d := game.BanditAdmissionDeclaration{ActorID: f.actor, LocationID: scene.LocationID, NPCID: npc, StatBlock: slug, Revision: q.Revision, Admit: &yes, Distance: &feet, Visible: &yes, Cover: cover, Light: "bright", Obscurement: "none", ClearGround: &yes}
	if q.NeedsFreshAttestation {
		d.FreshUninjured = &yes
	}
	return d
}

func (f ruledTable) admit(slug string, npc uuid.UUID, feet int, cover string) {
	f.t.Helper()
	f.must(f.rulings().SetBanditAdmission(context.Background(), f.campaign, testUserID, f.declaration(slug, npc, feet, cover)))
}

func (f ruledTable) start(npc uuid.UUID) engine.PreparedAction {
	f.t.Helper()
	return f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart, EntryID: f.weapon.String()}), npc)
}

func (f ruledTable) act(request engine.PreparedAction) *engine.TurnResult {
	f.t.Helper()
	result, err := f.rulings().ConfirmAction(context.Background(), f.campaign, request)
	f.must(err)
	return result
}

func (f ruledTable) encounter() *combat.Encounter {
	f.t.Helper()
	enc, err := game.ReadEncounter(context.Background(), testPool, f.campaign)
	f.must(err)
	if enc == nil {
		f.t.Fatal("no encounter")
	}
	return enc
}

// A level 5 Fighter meets a Skeleton and a Wolf in one ruled fight, defeats
// both and earns their XP. Neither can be ruled again.
func TestIntegrationRuledFoesJoinOneFightAndAwardExperience(t *testing.T) {
	f := newRuledTable(t)
	skeleton, wolf := f.creature("Bones"), f.creature("Fang")
	f.disclose("Bones")
	f.disclose("Fang")

	scene := f.scene("skeleton")
	if scene.Level != 5 || scene.Budget != (srd521.EncounterBudgets{Low: 500, Moderate: 750, High: 1100}) || scene.AdmittedXP != 0 {
		t.Fatalf("budget: %+v", scene)
	}
	i := slices.IndexFunc(scene.StatBlocks, func(b game.RuledStatBlock) bool { return b.Slug == "skeleton" })
	if i < 0 || !reflect.DeepEqual(scene.StatBlocks[i], game.RuledStatBlock{Slug: "skeleton", Name: "Skeleton", CR: "1/4", XP: 50}) || len(scene.StatBlocks) != len(game.RuledFoeSlugs()) {
		t.Fatalf("stat blocks: %+v", scene.StatBlocks)
	}

	f.admit("skeleton", skeleton, 5, "none")
	f.admit("wolf", wolf, 5, "half")
	if scene = f.scene(""); scene.AdmittedXP != 100 || len(scene.Candidates) != 2 {
		t.Fatalf("admitted: %+v", scene)
	}

	f.act(f.start(skeleton))
	enc := f.encounter()
	bones, ok := enc.FactsOf(skeleton)
	if !ok || bones.Foe == nil || bones.Foe.Slug != "skeleton" || bones.Space == nil || bones.Space.Cover != "none" {
		t.Fatalf("skeleton facts: %+v", bones)
	}
	fang, ok := enc.FactsOf(wolf)
	if !ok || fang.Beast == nil || fang.Space == nil || fang.Space.Cover != "half" {
		t.Fatalf("wolf facts: %+v", fang)
	}
	if f.number(`SELECT count(*) FROM npcs WHERE id=ANY($1) AND properties ? 'srd521_target'`, []uuid.UUID{skeleton, wolf}) != 0 {
		t.Fatal("the ruling wrote a trusted property")
	}
	if f.number(`SELECT hp FROM npcs WHERE id=$1`, skeleton) != 13 || f.number(`SELECT hp FROM npcs WHERE id=$1`, wolf) != 11 {
		t.Fatal("fresh Hit Points were not the stat blocks' averages")
	}

	var last *engine.TurnResult
	for range 12 {
		enc = f.encounter()
		if enc.Status != "active" {
			break
		}
		attack := f.previewIntent(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: f.weapon.String()})
		if !enc.Active().Player || !attack.Available {
			last = f.act(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil))
			continue
		}
		target := skeleton
		if !enc.Living(target) {
			target = wolf
		}
		last = f.act(f.request(attack, target))
	}
	if enc = f.encounter(); enc.Status != "completed" {
		t.Fatalf("still %s: %+v", enc.Status, enc.Actors)
	}
	var payload struct {
		Award *engine.ExperienceAward `json:"experience_award"`
	}
	f.must(json.Unmarshal(last.AppliedToolCalls[0].Result, &payload))
	if award := payload.Award; award == nil || award.XP != 100 || f.number(`SELECT experience FROM player_characters WHERE id=$1`, f.actor) != classLevelXP[5]+100 {
		t.Fatalf("experience: %+v %s", payload.Award, last.Narrative)
	}

	// Even restored to life, a creature whose XP was earned stays ineligible.
	f.exec(`UPDATE npcs SET alive=true,hp=5 WHERE id=ANY($1)`, []uuid.UUID{skeleton, wolf})
	for _, name := range []string{"Bones", "Fang"} {
		if _, err := f.rulings().PreviewBanditDisclosure(context.Background(), f.campaign, testUserID, f.actor, name); !errors.Is(err, engine.ErrRulingNotFound) {
			t.Fatalf("%s disclosed again: %v", name, err)
		}
	}
	if scene = f.scene("skeleton"); len(scene.Candidates) != 0 {
		t.Fatalf("offered again: %+v", scene.Candidates)
	}
}

func TestIntegrationRuledFoeRefusals(t *testing.T) {
	ctx := context.Background()
	f := newRuledTable(t)
	bones := f.creature("Bones")
	f.disclose("Bones")
	d := f.declaration("skeleton", bones, 5, "none")

	// Another account, with or without a character in the campaign, is refused.
	q := statedb.New(testPool)
	other, err := q.CreateUser(ctx, t.Name()+uuid.NewString())
	f.must(err)
	stranger := db.FromPgUUID(other.ID)
	t.Cleanup(func() { _, _ = testPool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, other.ID) })
	refused := func() {
		t.Helper()
		if err := f.rulings().SetBanditAdmission(ctx, f.campaign, stranger, d); !errors.Is(err, engine.ErrRulingNotFound) {
			t.Fatalf("set: %v", err)
		}
		if _, err := f.rulings().ListBanditAdmissions(ctx, f.campaign, stranger, f.actor, "skeleton"); !errors.Is(err, engine.ErrRulingNotFound) {
			t.Fatalf("list: %v", err)
		}
	}
	refused()
	var seat uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,status,abilities,current_location_id)
      SELECT campaign_id,$2,'Guest',stats,hp,max_hp,level,status,abilities,current_location_id FROM player_characters WHERE id=$1 RETURNING id`, f.actor, other.ID).Scan(&seat))
	refused()

	f.must(f.rulings().SetBanditAdmission(ctx, f.campaign, testUserID, d))
	// The reviewed revision cannot re-arm or replace the saved ruling.
	var refusal engine.RulingRefusal
	if err := f.rulings().SetBanditAdmission(ctx, f.campaign, testUserID, d); !errors.As(err, &refusal) || !refusal.Conflict {
		t.Fatalf("stale revision: %v", err)
	}
	refusedStart := func(request engine.PreparedAction) {
		t.Helper()
		if _, err := f.rulings().ConfirmAction(ctx, f.campaign, request); !errors.Is(err, engine.ErrActionRefresh) {
			t.Fatalf("confirm: %v", err)
		}
		if f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND hp IS NULL`, bones) != 1 {
			t.Fatal("refused initiative wrote Hit Points")
		}
	}
	revoked := f.start(bones)
	current := f.declaration("skeleton", bones, 5, "none")
	no := false
	f.must(f.rulings().SetBanditAdmission(ctx, f.campaign, testUserID, game.BanditAdmissionDeclaration{ActorID: f.actor, LocationID: current.LocationID, NPCID: bones, Revision: current.Revision, Admit: &no}))
	refusedStart(revoked)

	f.admit("skeleton", bones, 5, "none")
	stale := f.start(bones)
	f.exec(`UPDATE npcs SET updated_at=clock_timestamp() WHERE id=$1`, bones)
	refusedStart(stale)
	if scene := f.scene("skeleton"); len(scene.Candidates) != 0 || scene.AdmittedXP != 0 {
		t.Fatalf("a changed creature stayed admitted: %+v", scene)
	}
}

// A request without a stat block keeps the earlier behaviour: it rules a
// Bandit and replaces every other pending admission.
func TestIntegrationRuledFoeLegacyBanditRequest(t *testing.T) {
	ctx := context.Background()
	f := newRuledTable(t)
	bones, thug := f.creature("Bones"), f.creature("Thug")
	f.disclose("Bones")
	f.disclose("Thug")
	f.admit("skeleton", bones, 5, "none")
	d := f.declaration("", thug, 5, "none")
	f.must(f.rulings().SetBanditAdmission(ctx, f.campaign, testUserID, d))
	var admitted []string
	f.must(testPool.QueryRow(ctx, `SELECT array_agg(stat_block||' '||admitted::text ORDER BY stat_block) FROM srd521_bandit_admissions WHERE campaign_id=$1`, f.campaign).Scan(&admitted))
	if !slices.Equal(admitted, []string{"bandit true", "skeleton false"}) {
		t.Fatalf("saved: %v", admitted)
	}
	f.act(f.start(thug))
	if facts, ok := f.encounter().FactsOf(thug); !ok || facts.Bandit == nil {
		t.Fatalf("bandit facts: %+v", facts)
	}
	if _, ok := f.encounter().FactsOf(bones); ok {
		t.Fatal("the replaced admission joined")
	}
}

// grazingDice rolls 18 on every d20 and 2 on every other die.
type grazingDice struct{}

func (grazingDice) Intn(n int) int {
	if n == 20 {
		return 17
	}
	return 1
}

// Every offered stat block can be ruled for an existing creature and join an
// encounter, and the character's turn can follow. The ones without rules of their own
// attack a level 20 character beside them, with low damage.
func TestIntegrationRuledFoeEveryStatBlockStartsAFight(t *testing.T) {
	own := append(srd521.FoeRosterSlugs(), game.BanditStatBlock, "wolf", "brown-bear")
	for _, slug := range game.RuledFoeSlugs() {
		t.Run(slug, func(t *testing.T) {
			f := newRuledTable(t)
			feet, generic := 30, !slices.Contains(own, slug)
			if generic {
				f, feet = ruledTable{newResourceTable(t, "fighter", 20, 10)}, 5
				f.exec(`DELETE FROM npcs WHERE id=$1`, f.target)
			}
			rulings, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(grazingDice{}))
			f.must(err)
			act := func(request engine.PreparedAction) {
				_, err := rulings.ConfirmAction(context.Background(), f.campaign, request)
				f.must(err)
			}
			full := f.number(`SELECT hp FROM player_characters WHERE id=$1`, f.actor)
			id := f.creature("Stranger")
			f.disclose("Stranger")
			f.admit(slug, id, feet, "none")
			act(f.start(id))
			enc := f.encounter()
			if enc.Status != "active" || !enc.Living(id) {
				t.Fatalf("encounter: %+v", enc)
			}
			if !enc.Active().Player {
				t.Fatalf("the foe kept the turn: %+v", enc.Actors)
			}
			act(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil))
			hp := f.number(`SELECT hp FROM player_characters WHERE id=$1`, f.actor)
			if quiet := slug == "seahorse" || slug == "shrieker-fungus"; generic && (hp == full) != quiet {
				t.Fatalf("the character has %d Hit Points after its turns", hp)
			}
		})
	}
}
