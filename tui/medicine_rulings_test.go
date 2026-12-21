package tui

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	"github.com/google/uuid"
)

type medicineTUIFixture struct {
	rulingMock
	helper, secret, named uuid.UUID
	helperReads           int
	revision              string
	attempts              []game.MedicineHelperDeclaration
	saves                 int
	aidRequests           []engine.PreparedAction
	uncertain             bool
}

func (f *medicineTUIFixture) FindActor(context.Context, uuid.UUID, string) (engine.Actor, error) {
	return engine.Actor{ID: f.named, Name: "Named patient"}, nil
}
func (f *medicineTUIFixture) RulingScene(ctx context.Context, campaign, owner, actor uuid.UUID) (*game.RulingScene, error) {
	v, err := f.rulingMock.RulingScene(ctx, campaign, owner, actor)
	if named, ok := engine.ActorFromContext(ctx); err == nil && ok {
		v.Actor = named
	}
	return v, err
}

func (f *medicineTUIFixture) ListMedicineHelpers(_ context.Context, _, owner, actor uuid.UUID) (*game.MedicineHelperScene, error) {
	if f.owner != owner || (f.actor != actor && f.named != actor) {
		return nil, engine.ErrRulingNotFound
	}
	f.helperReads++
	return &game.MedicineHelperScene{LocationID: f.from, Helpers: []game.MedicineHelperChoice{{ID: f.helper, Name: "Disclosed Priest Acolyte", Revision: f.revision}}}, nil
}

func (f *medicineTUIFixture) DeclareMedicineHelper(_ context.Context, _, owner uuid.UUID, d game.MedicineHelperDeclaration) (uuid.UUID, error) {
	f.attempts = append(f.attempts, d)
	if f.owner != owner || d.ActorID != f.actor || d.LocationID != f.from || d.NPCID != f.helper || d.Revision != f.revision || !d.Valid() {
		return uuid.Nil, errors.New("stale or unauthorized")
	}
	f.saves++
	return f.secret, nil
}

func (f *medicineTUIFixture) PreviewPack(context.Context, uuid.UUID, uuid.UUID) (*game.ActionPreview, error) {
	return nil, engine.ErrActionRefresh
}
func (f *medicineTUIFixture) PreviewAllyAid(_ context.Context, _ uuid.UUID, entry string) (*game.ActionPreview, error) {
	p := &game.ActionPreview{Intent: game.ActionIntent{Kind: srd521.AllyAid, ActorID: f.actor, EntryID: entry}, ExpectedRevision: "signed-native-medicine", Reason: "No such aid was authorized."}
	if entry == srd521.AllyAidMedicine && f.saves > 0 {
		p.Available = true
		p.Targets = []game.ActionTarget{{ID: f.helper, Label: "Disclosed Priest Acolyte"}}
		p.Options = []string{"Preview Medicine stabilization."}
	}
	return p, nil
}
func (f *medicineTUIFixture) ConfirmAction(_ context.Context, _ uuid.UUID, r engine.PreparedAction) (*engine.TurnResult, error) {
	f.aidRequests = append(f.aidRequests, r)
	if f.uncertain {
		return nil, errors.New("delivery uncertain")
	}
	return &engine.TurnResult{Narrative: "The Priest Acolyte stabilized you."}, nil
}

func TestTUIMedicineAuthoringAndNativeRetry(t *testing.T) {
	f := &medicineTUIFixture{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}, helper: uuid.New(), secret: uuid.New(), revision: "medicine-helper-v1:" + strings.Repeat("a", 64)}
	u := newExplorationTUI(t, &f.explorationMock)
	u.a.engine = f
	u.a.campaign.CreatedBy = dbutil.ToPgtype(f.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(uuid.New())
	u.send("/gm medicine")
	if f.helperReads != 0 {
		t.Fatal("nonowner reached discovery")
	}
	u.a.enableRulings(f.owner)
	refresh := func() {
		t.Helper()
		u.send("/gm")
		u.send("/gm medicine")
		u.shows(f.helper.String())
		u.shows("disclosed candidate")
	}
	refresh()
	if strings.Contains(u.a.narrativeView().View(), "printed Medicine +4") {
		t.Fatal("unconfirmed candidate displayed as qualified")
	}
	command := "/gm medicine " + f.helper.String() + " 5 conscious-willing-clear"
	u.send("/gm medicine " + uuid.NewString() + " 5 conscious-willing-clear")
	u.send("/confirm-gm")
	u.send("/gm medicine " + f.helper.String() + " 6 conscious-willing-clear")
	u.send("/confirm-gm")
	u.send(command)
	u.send("/cancel-gm")
	u.send("/confirm-gm")
	if len(f.attempts) != 0 {
		t.Fatal("unknown/out-of-reach/cancel issued a declaration")
	}
	u.send(command)
	f.revision = "medicine-helper-v1:" + strings.Repeat("b", 64)
	u.send("/confirm-gm")
	if f.saves != 0 || len(f.attempts) != 1 {
		t.Fatal("stale ruling changed state")
	}
	refresh()
	u.send(command)
	if len(f.attempts) != 1 {
		t.Fatal("prepare wrote")
	}
	u.send("/confirm-gm")
	u.shows("printed Medicine +4")
	if f.saves != 1 || len(f.attempts) != 2 || f.attempts[1].Revision != f.revision {
		t.Fatal("wrong saved declaration")
	}
	if strings.Contains(u.a.narrativeView().View(), f.secret.String()) || strings.Contains(u.a.narrativeView().View(), f.revision) {
		t.Fatal("private authoring data leaked to terminal narrative")
	}
	u.send("/ally-aid potion " + uuid.NewString() + " " + f.helper.String())
	u.send("/confirm-ally-aid")
	if len(f.aidRequests) != 0 {
		t.Fatal("Medicine authorization admitted a Potion")
	}
	u.send("/ally-aid medicine")
	u.shows(f.helper.String())
	u.send("/ally-aid medicine " + f.helper.String())
	f.uncertain = true
	u.send("/confirm-ally-aid")
	f.uncertain = false
	u.send("/confirm-ally-aid")
	if len(f.aidRequests) != 2 || !reflect.DeepEqual(f.aidRequests[0], f.aidRequests[1]) {
		t.Fatal("native retry changed request")
	}
	r := f.aidRequests[0]
	if r.ActionID == uuid.Nil || r.ExpectedRevision != "signed-native-medicine" || r.Intent.ActorID != f.actor || r.Intent.EntryID != srd521.AllyAidMedicine || r.TargetID != f.helper {
		t.Fatalf("wrong Medicine binding: %+v", r)
	}
}

func TestTUIMedicineCachesAndPendingAreBoundToNamedActor(t *testing.T) {
	f := &medicineTUIFixture{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New()}, named: uuid.New(), helper: uuid.New(), revision: "medicine-helper-v1:" + strings.Repeat("a", 64)}
	u := newExplorationTUI(t, &f.explorationMock)
	u.a.engine = f
	u.a.campaign.CreatedBy = dbutil.ToPgtype(f.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(f.owner)
	send := func(input string) {
		t.Helper()
		model, cmd := u.a.Update(narrative.SubmitMsg{Input: input})
		u.a = model.(App)
		for cmd != nil {
			model, cmd = u.a.Update(cmd())
			u.a = model.(App)
		}
	}
	send("/gm")
	send("/gm medicine")
	send("/as Named /gm medicine")
	if f.helperReads != 1 || len(f.attempts) != 0 || u.a.records.gm.medicine != nil {
		t.Fatal("cached patient used for another named actor")
	}
	send("/as Named /gm")
	send("/as Named /gm medicine")
	if f.helperReads != 2 || u.a.records.gm.medicine.actor != f.named {
		t.Fatal("named refresh did not bind exact actor")
	}
	send("/gm")
	send("/gm medicine")
	send("/gm medicine " + f.helper.String() + " 5 conscious-willing-clear")
	if u.a.records.gm.pending == nil {
		t.Fatal("valid original ruling wasn't prepared")
	}
	send("/as Named /confirm-gm")
	if len(f.attempts) != 0 || u.a.records.gm.pending == nil {
		t.Fatal("explicit /as confirmation bypassed actor command gateway")
	}
	// Also refuse if an explicit inherited context reaches the ruling handler.
	base := u.a.ctx
	u.a.ctx = engine.WithActor(base, f.named)
	if cmd, ok := u.a.updateRulings(narrative.SubmitMsg{Input: "/confirm-gm"}); !ok || cmd != nil || u.a.records.gm.pending == nil {
		t.Fatal("scoped mismatch launched or discarded exact original ruling")
	}
	u.a.ctx = base
	send("/confirm-gm")
	if f.saves != 1 || len(f.attempts) != 1 || f.attempts[0].ActorID != f.actor {
		t.Fatal("correct-context retry did not confirm original")
	}
	send("/gm")
	send("/gm medicine")
	send("/gm medicine " + f.helper.String() + " 5 conscious-willing-clear")
	cached := u.a.records.gm.medicine
	reads := f.helperReads
	send("/as Named /gm medicine")
	send("/as Named /gm medicine " + f.helper.String() + " 5 conscious-willing-clear")
	if u.a.records.gm.pending == nil || u.a.records.gm.medicine != cached || len(f.attempts) != 1 || f.helperReads != reads {
		t.Fatal("cross-actor Medicine request lost a valid draft, browsed another actor, or wrote")
	}
	send("/confirm-gm")
	if f.saves != 2 || len(f.attempts) != 2 || !reflect.DeepEqual(f.attempts[0], f.attempts[1]) {
		t.Fatal("correct context did not confirm the original exact operands")
	}
}
