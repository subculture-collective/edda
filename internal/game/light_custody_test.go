package game

import (
	"fmt"
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestTouchableLightObjectsWithCommittedCustody(t *testing.T) {
	free, packed, cargo, nest, scene, bag := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	objects := []LightObject{
		{ID: free, Carried: true}, {ID: packed, Carried: true}, {ID: cargo, Carried: true},
		{ID: nest, Carried: true}, {ID: scene, Carried: false},
	}
	gear := []gearRecord{{ID: bag, Quantity: 1, Properties: []byte(fmt.Sprintf(`{"srd521_item":%q,%q:[%q]}`, srd521.BackpackIdentity, srd521.BackpackContentsKey, packed))}}
	transports := []Transport{{State: TransportState{Arrangement: &Arrangement{Cargo: []CargoEntry{{ItemID: cargo}, {ItemID: bag, Contents: []uuid.UUID{nest}}}}}}}
	got, err := touchableLightObjects(objects, transports, gear)
	if err != nil || !slices.Equal(got, []LightObject{objects[0], objects[4]}) {
		t.Fatalf("touchable objects %+v err %v", got, err)
	}
	got, err = touchableLightObjects(objects, nil, nil)
	if err != nil || !slices.Equal(got, objects) {
		t.Fatalf("restored access %+v err %v", got, err)
	}
}
