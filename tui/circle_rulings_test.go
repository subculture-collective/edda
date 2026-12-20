package tui

import (
	"context"
	"errors"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

type circleTUIFixture struct {
	rulingMock
	world    uuid.UUID
	rev      time.Time
	reads    int
	declared []srd521.CircleFloorDeclaration
	bound    []srd521.CircleRuling
}

func (f *circleTUIFixture) CircleAuthoring(_ context.Context, _, owner, actor uuid.UUID) (*game.CircleAuthoringView, error) {
	f.reads++
	if owner != f.owner || actor != f.actor {
		return nil, errors.New("wrong owner or actor")
	}
	return &game.CircleAuthoringView{Actor: actor, Scene: f.from, Revision: f.rev, CalendarKnown: true,
		Floors:       []game.CircleFloorView{{ID: f.world, Plane: "material", Center: [3]int{1, 2, 3}, Permanent: true}},
		Destinations: []game.CircleDestinationView{{ID: f.to, Label: "Wood"}},
	}, nil
}
func (f *circleTUIFixture) RegisterCircleFloor(_ context.Context, _, owner, actor uuid.UUID, rev time.Time, d srd521.CircleFloorDeclaration) (*srd521.CircleFloor, error) {
	if owner != f.owner || actor != f.actor || rev != f.rev {
		return nil, errors.New("wrong binding")
	}
	f.declared = append(f.declared, d)
	return &srd521.CircleFloor{}, nil
}
func (f *circleTUIFixture) SetCircleTeleport(_ context.Context, _, owner, actor uuid.UUID, r srd521.CircleRuling) error {
	if owner != f.owner || actor != f.actor {
		return errors.New("wrong binding")
	}
	f.bound = append(f.bound, r)
	return nil
}

func TestTUICircleAuthoringOwnerAndExactBindings(t *testing.T) {
	f := &circleTUIFixture{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}, world: uuid.New(), rev: time.Unix(123, 0)}
	u := newExplorationTUI(t, &f.explorationMock)
	u.a.engine = f
	u.a.campaign.CreatedBy = dbutil.ToPgtype(f.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(uuid.New())
	u.send("/gm circle")
	if f.reads != 0 {
		t.Fatal("foreign TUI reached owner API")
	}
	u.a.enableRulings(f.owner)
	refresh := func() {
		t.Helper()
		u.send("/gm")
		u.send("/gm circle")
		u.shows(f.world.String())
		u.shows("Known destinations for this caster")
		u.shows(f.to.String() + " · Wood")
	}
	refresh()
	u.send("/gm circle floor material 10 20 30")
	u.send("/cancel-gm")
	u.send("/confirm-gm")
	if len(f.declared) != 0 {
		t.Fatal("cancelled survey wrote")
	}
	u.send("/gm circle floor material 10 bad 30")
	u.send("/confirm-gm")
	if len(f.declared) != 0 {
		t.Fatal("invalid survey wrote")
	}
	u.send("/gm circle floor material 10 20 30")
	if len(f.declared) != 0 {
		t.Fatal("survey preview wrote")
	}
	u.send("/confirm-gm")
	u.send("/confirm-gm")
	if len(f.declared) != 1 {
		t.Fatalf("surveys = %d", len(f.declared))
	}
	d := f.declared[0]
	if d.Scene != f.from || d.Plane != "material" || len(d.Center) != 3 || *d.Center[0] != 10 || *d.Center[1] != 20 || *d.Center[2] != 30 || !d.Solid || d.Radius != 5 || d.ExistingSigil != "" {
		t.Fatalf("survey = %+v", d)
	}
	refresh()
	dest := f.to
	u.send("/gm circle place " + f.world.String() + " " + f.world.String() + " 10")
	u.send("/confirm-gm")
	if len(f.bound) != 0 {
		t.Fatal("registered survey floor accepted as an unknown destination")
	}
	u.send("/gm circle place " + f.world.String() + " " + dest.String() + " 11")
	u.send("/confirm-gm")
	if len(f.bound) != 0 {
		t.Fatal("invalid distance reached owner API")
	}
	u.send("/gm circle place " + f.world.String() + " " + dest.String() + " 10")
	if len(f.bound) != 0 {
		t.Fatal("placement preview wrote")
	}
	u.send("/confirm-gm")
	if len(f.bound) != 1 {
		t.Fatal("missing placement")
	}
	p := f.bound[0].Placement
	if p.FloorID != f.world || p.Destination != dest || p.ActorRevision == nil || *p.ActorRevision != f.rev || p.Scene != f.from || p.Distance != 10 || p.Plane != "material" || !p.Ground || p.Radius != 5 {
		t.Fatalf("placement = %+v", p)
	}
	refresh()
	u.send("/gm circle study " + uuid.NewString())
	u.send("/confirm-gm")
	if len(f.bound) != 1 {
		t.Fatal("unlisted world ID reached owner API")
	}
	u.send("/gm circle study " + f.world.String())
	u.send("/confirm-gm")
	if len(f.bound) != 2 || f.bound[1].Observed == nil || *f.bound[1].Observed != (srd521.CircleSigil{WorldID: f.world}) {
		t.Fatalf("expected only discovered world ID: %+v", f.bound)
	}
}
