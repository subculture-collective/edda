package srd521

// Lifestyle Expenses (SRD 5.2.1 p. 101) and the Food, Drink, and Lodging table
// (pp. 101-102). The source gives no lifestyle a consequence, so nothing here
// changes a d20 Test, condition, rest or Hit Point.

const (
	LifestyleSourceID  = "srd-5.2.1:content/equipment/lifestyle-expenses"
	ProvisionsSourceID = "srd-5.2.1:content/equipment/food-drink-and-lodging"
)

// Lifestyle is one lifestyle and its price per day.
type Lifestyle struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	DailyCP  int64  `json:"daily_price_cp"`
	PeriodCP int64  `json:"period_price_cp,omitempty"`
}

// Lifestyles lists the seven lifestyles in the source's order.
func Lifestyles() []Lifestyle {
	return []Lifestyle{
		{ID: "wretched", Name: "Wretched", DailyCP: 0},
		{ID: "squalid", Name: "Squalid", DailyCP: 10},
		{ID: "poor", Name: "Poor", DailyCP: 20},
		{ID: "modest", Name: "Modest", DailyCP: 100},
		{ID: "comfortable", Name: "Comfortable", DailyCP: 200},
		{ID: "wealthy", Name: "Wealthy", DailyCP: 400},
		{ID: "aristocratic", Name: "Aristocratic", DailyCP: 1000},
	}
}

// LifestyleNamed returns one of the seven lifestyles.
func LifestyleNamed(id string) (Lifestyle, bool) {
	for _, l := range Lifestyles() {
		if l.ID == id {
			return l, true
		}
	}
	return Lifestyle{}, false
}

// The lifestyle period units. The source defines the length of neither.
const (
	PeriodWeek  = "week"
	PeriodMonth = "month"
)

// MaxPeriodDays bounds the GM's day count for one lifestyle period.
const MaxPeriodDays = 366

// Provision is one row of the Food, Drink, and Lodging table. Inclusion reports
// whether the GM may mark one purchase of the row as part of a lifestyle: only
// an Inn Stay per Day or a Meal.
type Provision struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	PriceCP   int64  `json:"price_cp"`
	Inclusion bool   `json:"inclusion,omitempty"`
}

// MaxProvisionQuantity bounds one purchase.
const MaxProvisionQuantity = 100

// Provisions lists the seventeen rows in table order. There is no Wretched row.
func Provisions() []Provision {
	rows := []Provision{
		{ID: "ale", Name: "Ale (mug)", PriceCP: 4},
		{ID: "bread", Name: "Bread (loaf)", PriceCP: 2},
		{ID: "cheese", Name: "Cheese (wedge)", PriceCP: 10},
	}
	graded := func(prefix, label string, prices ...int64) {
		for i, grade := range []struct{ id, name string }{{"squalid", "Squalid"}, {"poor", "Poor"}, {"modest", "Modest"}, {"comfortable", "Comfortable"}, {"wealthy", "Wealthy"}, {"aristocratic", "Aristocratic"}} {
			rows = append(rows, Provision{ID: prefix + "-" + grade.id, Name: label + " (" + grade.name + ")", PriceCP: prices[i], Inclusion: true})
		}
	}
	graded("inn-stay", "Inn Stay per Day", 7, 10, 50, 80, 200, 400)
	graded("meal", "Meal", 1, 2, 10, 20, 30, 60)
	return append(rows,
		Provision{ID: "wine-common", Name: "Wine (bottle), Common", PriceCP: 20},
		Provision{ID: "wine-fine", Name: "Wine (bottle), Fine", PriceCP: 1000})
}

// ProvisionNamed returns one table row.
func ProvisionNamed(id string) (Provision, bool) {
	for _, p := range Provisions() {
		if p.ID == id {
			return p, true
		}
	}
	return Provision{}, false
}

// SheetLifestyle is the open GM period and the character's recorded choice in
// it. IncludedRows lists rows with an unused GM inclusion mark.
type SheetLifestyle struct {
	PeriodID     string      `json:"period_id"`
	Unit         string      `json:"unit"`
	Days         int         `json:"days"`
	Choice       string      `json:"choice,omitempty"`
	Options      []Lifestyle `json:"options"`
	IncludedRows []string    `json:"included_rows,omitempty"`
}
