package srd521

import (
	"github.com/google/uuid"
	"testing"
)

func TestOilDouseExactSource(t *testing.T) {
	if OilDouseDC(2, 2) != 12 {
		t.Fatal("DC")
	}
	c := &OilCoating{ActionID: uuid.New(), CasterID: uuid.New(), StartedAt: 100, ExpiresAt: 160}
	if c.Live(99) || !c.Live(100) || !c.Live(159) || c.Live(160) {
		t.Fatal(c)
	}
	r := WithBurningOil(nil, 10, 10)
	if r.OilExtra != 5 || r.Before != 10 || r.After != 10 || len(r.Applied) != 0 {
		t.Fatal(r)
	}
}
