//go:build integration

package handlers_test

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationFlyLanding(t *testing.T) {
	ctx := t.Context()
	e := newCircleEnv(t, "Fly landing")
	e.entitle(srd521.FlySpell, srd521.FeatherFallSpell)
	e.setClock(1000)
	no, yes, height := false, true, 30
	fall := game.DeclaredFall{Landing: srd521.FallSolid, Flying: &yes, OntoCreature: &no, FallPrevention: &no}
	rule := func(actor uuid.UUID) (*game.DeclaredFall, error) {
		return e.engine().DeclareFall(ctx, e.campaign, testUserID, actor, fall)
	}
	pending := func(actor uuid.UUID) string {
		return e.scalar(`SELECT COALESCE(stats#>>'{srd521_fall,id}','') FROM player_characters WHERE id=$1`, actor)
	}
	e.cast("fly", 4, e.mira, e.bram)
	if _, err := rule(e.mira); err == nil {
		t.Fatal("inferred altitude")
	}
	fall.HeightFeet = &height
	if _, err := rule(uuid.New()); err == nil {
		t.Fatal("foreign recipient")
	}
	landing, err := rule(e.mira)
	e.must(err)
	_, err = rule(e.bram)
	e.must(err)
	height = 0
	_, err = rule(e.bram)
	e.must(err)
	if pending(e.mira) != "" || pending(e.bram) != "" {
		t.Fatal("fell while flying")
	}
	req := e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.EndConcentration})
	f := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: e.campaign, actor: e.mira}, faces: &fallFaces{}}
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	if pending(e.mira) != landing.ID || pending(e.bram) != "" || e.concentrating() != "" {
		t.Fatal("wrong recipient or grounded fall")
	}
	e.cast("feather-fall", 1, e.mira)
	land := e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.FallResolve, EntryID: landing.ID})
	got := receiptAs[srd521.FallReceipt](t, e.confirm(land))
	if !got.FeatherFall || got.Damage != 0 || got.ProneAfter || pending(e.mira) != "" {
		t.Fatalf("Feather Fall %+v", got)
	}
	e.cast("fly", 3, e.mira)
	height = 20
	landing, err = rule(e.mira)
	e.must(err)
	tx, err := testPool.Begin(ctx)
	e.must(err)
	_, _, _, err = db.AdvanceCampaignTime(ctx, tx, e.campaign, 0, 10)
	e.must(err)
	e.must(tx.Rollback(ctx))
	if pending(e.mira) != "" || e.sheetOf(e.mira).FlySpeed != 60 {
		t.Fatal("rollback lost flight")
	}
	_, _, _, err = db.AdvanceCampaignTime(ctx, testPool, e.campaign, 0, 10)
	e.must(err)
	if pending(e.mira) != landing.ID || e.sheetOf(e.mira).FlySpeed != 0 {
		t.Fatal("clock did not end Fly")
	}
	got = receiptAs[srd521.FallReceipt](t, e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.FallResolve, EntryID: landing.ID})))
	if got.DiceCount != 2 || got.Damage != 6 || !got.ProneAfter || got.FeatherFall {
		t.Fatalf("landing %+v", got)
	}
}

// Each caster maintains a separate Fly. Replacing the first spell must leave
// the second caster and the recipient's eventual landing intact.
func TestIntegrationFlyOverlappingSources(t *testing.T) {
	e := newCircleEnv(t, "Two flights")
	e.entitle(srd521.FlySpell)
	e.setClock(900)
	other := e.character("Iona", []byte(e.scalar("SELECT stats::text FROM player_characters WHERE id=$1", e.mira)), 11, 80, 85000)
	target := e.targetRuling(5, "none", true)
	target["actor_ids"] = []uuid.UUID{other}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(target))
	e.cast("fly", 3, e.mira)
	second := e.spell("fly", 3)
	second.ActorID = other
	e.confirm(e.request(second, e.mira))
	end := game.ActionIntent{ActorID: other, Kind: srd521.EndConcentration}
	stale := e.request(end)
	height, yes, no := 30, true, false
	landing, err := e.engine().DeclareFall(t.Context(), e.campaign, testUserID, e.mira, game.DeclaredFall{
		HeightFeet: &height, Landing: srd521.FallSolid, Flying: &yes, OntoCreature: &no, FallPrevention: &no,
	})
	e.must(err)
	e.cast("blur", 2, e.mira)
	e.refused(stale)
	pending := func() string {
		return e.scalar("SELECT stats#>>'{srd521_fall,id}' FROM player_characters WHERE id=$1", e.mira)
	}
	if pending() != "" || e.sheetOf(e.mira).FlySpeed != 60 {
		t.Fatal("lost the second source of flight")
	}
	e.confirm(e.request(end))
	if pending() != landing.ID || e.sheetOf(e.mira).FlySpeed != 0 || e.concentrating() != "blur" {
		t.Fatal("last Fly did not cause exactly one fall or ended Blur")
	}
}
