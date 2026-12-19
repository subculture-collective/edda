package game

import (
	"testing"

	"github.com/google/uuid"
)

func TestMageHandRulingRequiresExactPointAndOperation(t *testing.T) {
	valid := MageHandRuling{Actor: uuid.New(), Location: uuid.New(), Revision: uuid.NewString(), ClearPath: true, PointDistance: 30, MoveFeet: 30, Object: uuid.New(), Operation: MageHandOpenDoor}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"", "attack", "lockpick", "activate-wand", "unlock", "steal"} {
		r := valid
		r.Operation = op
		if r.Validate() == nil {
			t.Errorf("allowed %q on an object", op)
		}
	}
	for _, change := range []func(*MageHandRuling){
		func(r *MageHandRuling) { r.PointDistance = 31 }, func(r *MageHandRuling) { r.PointDistance = -1 }, func(r *MageHandRuling) { r.ClearPath = false },
		func(r *MageHandRuling) { r.MoveFeet = 31 }, func(r *MageHandRuling) { r.Object = uuid.Nil }, func(r *MageHandRuling) { r.Actor = uuid.Nil }, func(r *MageHandRuling) { r.Location = uuid.Nil },
	} {
		r := valid
		change(&r)
		if r.Validate() == nil {
			t.Errorf("invalid ruling %+v", r)
		}
	}
}

func TestMageHandContainerNeedsKnownState(t *testing.T) {
	yes, no := true, false
	o := MageHandObject{Profile: mageHandProfile, Operation: MageHandOpenContainer, Open: &no}
	if o.validFor(o.Operation) {
		t.Fatal("assumed an unknown lock was open")
	}
	o.Locked = &yes
	if o.validFor(o.Operation) {
		t.Fatal("opened locked container")
	}
	o.Locked = &no
	if !o.validFor(o.Operation) {
		t.Fatal("refused unlocked container")
	}
	o.Locked = nil
	o.Operation, o.Item, o.Stored = MageHandRetrieve, uuid.New(), &yes
	if o.validFor(o.Operation) {
		t.Fatal("retrieved from a closed container")
	}
	o.Open = &yes
	if !o.validFor(o.Operation) {
		t.Fatal("refused open container")
	}
	o.WeightPounds = 11
	if o.validFor(o.Operation) {
		t.Fatal("lifted over 10 pounds")
	}
}
