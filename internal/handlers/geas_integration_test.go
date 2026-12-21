//go:build integration

package handlers_test

import (
	"context"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func (e *circleEnv) geasRuling(target uuid.UUID, command string, understands, suicidal bool) {
	e.t.Helper()
	e.rule("srd521_geas_ruling", map[string]any{"profile": "geas-v1", "location_id": e.location, "target_id": target, "command": command, "understands": understands, "suicidal": suicidal})
}

func (e *circleEnv) geas(id uuid.UUID) string {
	return e.scalar(`SELECT COALESCE(properties->>'srd521_geas','') FROM npcs WHERE id=$1`, id)
}

// #945: Geas needs the GM's ruling on the command, takes 1 minute without
// concentration, and Charms the creature that fails its Wisdom save for as long
// as the slot says, until it expires or Greater Restoration ends it.
func TestIntegrationGeas(t *testing.T) {
	e := newCircleEnv(t, "Geas")
	e.entitle("geas", "greater-restoration")
	warden := e.creature("Warden", 40, 30, "none")
	e.unavailable("geas", 5, "ruling on your command")

	// A ruling that leaves out what the creature understands, or that states the
	// wrong profile, is not guessed at.
	e.rule("srd521_geas_ruling", map[string]any{"profile": "geas-v1", "location_id": e.location, "target_id": warden, "command": "Guard the bridge", "suicidal": false})
	e.unavailable("geas", 5, "ruling on your command")
	e.rule("srd521_geas_ruling", map[string]any{"profile": "geas-v2", "location_id": e.location, "target_id": warden, "command": "Guard the bridge", "understands": true, "suicidal": false})
	e.unavailable("geas", 5, "ruling on your command")
	far := e.creature("Sentry", 40, 61, "none")
	e.geasRuling(far, "Guard the bridge", true, false)
	if p := e.prepare(e.spell("geas", 5)); p.Available {
		t.Fatalf("61 feet: %+v", p)
	}
	e.geasRuling(warden, "Guard the bridge", true, false)
	e.unavailable("geas", 4, "level 5")

	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(e.spell("geas", 5))
	preview := e.encode(p)
	if !p.Available || len(p.Targets) != 1 || e.dice.calls != 0 || campaignSnapshot(t, e.campaign) != before || !strings.Contains(preview, "Your command: Guard the bridge") || strings.Contains(preview, `"understands"`) || strings.Contains(preview, `"suicidal"`) {
		t.Fatalf("preview: %s", preview)
	}

	// A creature that can't understand succeeds, and a suicidal command ends the
	// spell: no dice, nothing on the creature, the slot spent.
	for _, tc := range []struct {
		understands, suicidal bool
		outcome               string
	}{{false, false, "succeeds automatically"}, {true, true, "the spell ends at once"}} {
		e.geasRuling(warden, "Guard the bridge", tc.understands, tc.suicidal)
		calls, slots := e.dice.calls, e.slotsLeft()
		cast := e.cast("geas", 5, warden)
		if !strings.Contains(cast.Results[0].Outcome, tc.outcome) || e.dice.calls != calls || e.geas(warden) != "" || e.slotsLeft() == slots {
			t.Fatalf("%s: %+v %q", tc.outcome, cast, e.geas(warden))
		}
		e.refill()
	}

	// d20 20 passes the save.
	e.geasRuling(warden, "Guard the bridge", true, false)
	e.dice.face = 20
	if saved := e.cast("geas", 5, warden); !strings.Contains(saved.Results[0].Outcome, "no Geas takes hold") || e.geas(warden) != "" {
		t.Fatalf("save: %+v %q", saved, e.geas(warden))
	}

	// d20 3 + Wisdom 1 fails DC 15.
	e.dice.face = 3
	e.refill()
	request := e.request(e.spell("geas", 5), warden)
	// A failed write of the Geas or of the history leaves nothing behind.
	before = campaignSnapshot(t, e.campaign)
	for _, stage := range [][2]string{{"npcs", "UPDATE"}, {"session_logs", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		_, err := e.engine().ConfirmAction(context.Background(), e.campaign, request)
		restore()
		if err == nil || !strings.Contains(err.Error(), "injected stage failure") || campaignSnapshot(t, e.campaign) != before || e.geas(warden) != "" {
			t.Fatalf("%v: %v", stage, err)
		}
	}
	// The same action ID returns the saved receipt without another roll.
	cast := receiptAs[srd521.CohortCastReceipt](t, e.confirmTwice(request))
	// The preview's revision is stale after the cast.
	stale := request
	stale.ActionID = uuid.New()
	e.refused(stale)
	stored := e.geas(warden)
	effect, ok := srd521.LiveGeas([]byte(`{"srd521_geas":`+stored+`}`), cast.TimeAfter)
	if !ok || effect.ExpiresAt != cast.TimeAfter+30*86400 || effect.CasterID != e.mira.String() || cast.TimeAfter-cast.TimeBefore != 60 || e.concentrating() != "" || !strings.Contains(cast.Results[0].Outcome, "for 30 days") {
		t.Fatalf("Geas: %+v %q", cast, stored)
	}
	// A second Geas is not offered on a creature already under one.
	e.refill()
	if p := e.prepare(e.spell("geas", 5)); p.Available {
		t.Fatalf("second Geas offered: %+v", p)
	}
	// After 30 days it is gone.
	e.setClock(effect.ExpiresAt)
	if p := e.prepare(e.spell("geas", 5)); !p.Available {
		t.Fatalf("after expiry: %+v", p)
	}

	// A level 7 slot holds for 365 days, not 366.
	e.promote()
	e.slots = "[4,3,3,3,2,1,1,0,0]"
	long := e.cast("geas", 7, warden)
	effect, ok = srd521.LiveGeas([]byte(`{"srd521_geas":`+e.geas(warden)+`}`), long.TimeAfter)
	if !ok || effect.ExpiresAt != long.TimeAfter+365*86400 {
		t.Fatalf("slot 7: %+v", effect)
	}
}

// #945: a level 9 Geas has no end of its own and Greater Restoration ends it.
// A creature under a Geas joins an encounter Charmed by its caster and does not
// attack, unless its stat block can't be Charmed.
func TestIntegrationGeasEndingsAndEncounter(t *testing.T) {
	e := newCircleEnv(t, "Geas endings")
	e.entitle("geas", "greater-restoration")
	e.slots = "[4,3,3,3,2,1,1,1,1]"
	e.exec(`UPDATE player_characters SET level=17,hp=122,max_hp=122,experience=225000,stats=jsonb_set(stats,'{srd521,casting,spell_cohort,slots}',$2::jsonb) WHERE id=$1`, e.mira, e.slots)
	acolyte := e.creature("Acolyte", 11, 5, "none")
	e.geasRuling(acolyte, "Leave the grove alone", true, false)
	forever := e.cast("geas", 9, acolyte)
	if effect, ok := srd521.LiveGeas([]byte(`{"srd521_geas":`+e.geas(acolyte)+`}`), forever.TimeAfter+1000*86400); !ok || effect.ExpiresAt != 0 || !strings.Contains(forever.Results[0].Outcome, "Greater Restoration") {
		t.Fatalf("slot 9: %+v", forever)
	}

	e.diamondDust(100)
	free := e.cast("greater-restoration:charmed", 5, acolyte)
	if !strings.Contains(free.Results[0].Outcome, "freed from its Geas") || e.geas(acolyte) != "" {
		t.Fatalf("Greater Restoration: %+v", free)
	}

	// Charmed, then fought: the creature takes its turn without attacking.
	e.refill()
	e.cast("geas", 5, acolyte)
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, acolyte, rosterRuling(t, e.mira, srd521.FoePriestAcolyte, 30))
	e.dice.queue = []int{18, 1}
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, acolyte))
	if !e.actorOf(acolyte).HasFrom(srd521.ConditionCharmed, e.mira.String()) {
		t.Fatalf("not Charmed: %+v", e.actorOf(acolyte).Conditions)
	}
	if turn := e.endTurnWith(20); len(turn.NPC) != 0 {
		t.Fatalf("a Charmed creature attacked: %+v", turn.NPC)
	}
}

// #945: a stat block that can't be Charmed takes no Geas.
func TestIntegrationGeasCharmImmunity(t *testing.T) {
	e := newCircleEnv(t, "Geas immunity")
	e.entitle("geas")
	armor := e.creature("Armor", 33, 30, "none")
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, armor, rosterRuling(t, e.mira, srd521.FoeAnimatedArmor, 30))
	e.geasRuling(armor, "Stand aside", true, false)
	cast := e.cast("geas", 5, armor)
	if !strings.Contains(cast.Results[0].Outcome, "can't be Charmed") || e.geas(armor) != "" || e.dice.calls != 0 {
		t.Fatalf("immune: %+v", cast)
	}
}
