package srd521

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// The crafting project ledger (#2114). One project has one start, a fixed day
// count, recorded workdays and one completion that creates one item. A working
// day is 8 hours and the days need not be consecutive (SRD 5.2.1 pp. 103 and
// 207). The record, the payment at the start and the one-workday-per-day bound
// are Edda adaptations. The ledger owns no formula, table, tool, proficiency or
// product rule: a procedure supplies an already validated descriptor.

const (
	// CraftStart opens a project and pays its cost once. It is a coin action.
	CraftStart = "craft-start"
	// CraftWorkday records 8 hours for every participant on one campaign day.
	CraftWorkday = "craft-workday"
)

// IsCrafting reports whether kind records work on an open project.
func IsCrafting(kind string) bool { return kind == CraftWorkday }

const (
	// CraftCostStatus marks a preview of a workday, which charges nothing.
	CraftCostStatus   = "none"
	CraftWorkdayHours = 8
	MaxCraftDays      = 3650
	// MaxCraftAssistants bounds the helpers one project can name.
	MaxCraftAssistants = 8
)

// CraftProduct is the one item a completed project creates.
type CraftProduct struct {
	// Identity is the catalogue variant ID.
	Identity string `json:"identity"`
	Name     string `json:"name"`
	ItemType string `json:"item_type"`
	// Slug is set only where an existing resolver reads the item by srd521_id.
	Slug   string `json:"slug,omitempty"`
	Rarity string `json:"rarity,omitempty"`
	Base   string `json:"base,omitempty"`
}

// CraftDescriptor is what a procedure supplies for one project. The start saves
// it whole.
type CraftDescriptor struct {
	Procedure string       `json:"procedure"`
	Product   CraftProduct `json:"product"`
	// Participants are character IDs, the crafter first.
	Participants []string `json:"participants"`
	Days         int      `json:"days"`
	CostCP       int64    `json:"cost_cp"`
	// Tool is the catalogue variant the crafter must own and every participant
	// must be proficient with. Empty means the procedure requires none.
	Tool     string `json:"tool,omitempty"`
	ToolName string `json:"tool_name,omitempty"`
	// Rulings are the kinds of GM ruling the procedure relied on. The start
	// attaches those rulings to the project; any other open one stays open.
	Rulings   []string `json:"rulings,omitempty"`
	SourceIDs []string `json:"source_ids"`
}

// Validate refuses a descriptor from a procedure that is not qualified, and one
// without a fixed product, participants, day count and cost.
func (d CraftDescriptor) Validate(qualified []CraftProcedure) error {
	procedure, ok := CraftProcedureFor(qualified, d.Product.Identity)
	if !ok || procedure.ID != d.Procedure {
		return errors.New("that procedure is not qualified for this product")
	}
	if d.Procedure == ProcedureEldritchScribing && (d.CostCP != 1500 || d.Days != 1 || len(d.Participants) != 1 ||
		d.Tool != "" || d.Product.Slug != "" || d.Product.Base != "" || len(d.Rulings) != 0) {
		return errors.New("invalid Eldritch Blast scribing descriptor")
	}
	if d.Procedure == ProcedureScrollScribing {
		if err := d.validateScribing(); err != nil {
			return err
		}
	}
	if d.Product.Name == "" || d.Product.ItemType == "" {
		return errors.New("the product needs a name and an item type")
	}
	if d.Days < 1 || d.Days > MaxCraftDays {
		return fmt.Errorf("the day count must be a whole number from 1 to %d", MaxCraftDays)
	}
	if d.CostCP < 1 || d.CostCP > MaxCoinPriceCP {
		return errors.New("the cost must be a positive whole number of Copper Pieces")
	}
	if len(d.Participants) == 0 || len(d.Participants) > MaxCraftAssistants+1 {
		return errors.New("a project needs its crafter and no more assistants than allowed")
	}
	for i, id := range d.Participants {
		if id == "" || slices.Contains(d.Participants[:i], id) {
			return errors.New("every participant is named once")
		}
	}
	return nil
}

// CraftWorker is one participant as a procedure sees it.
type CraftWorker struct {
	ID   string
	Name string
	// ToolProficiency is the tool the character's creation record names.
	ToolProficiency     string
	Arcana              bool
	PreparedDetectMagic bool
	ScribedCantrip      *ScribeValues `json:",omitempty"`
	// ClericScribe is the worker's own Cleric preparation (#2117).
	ClericScribe ClericScribe
}

func toolNameKey(name string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(name), "’", "'"))
}

// ProficientWith reports whether the worker's saved tool proficiency is name.
func (w CraftWorker) ProficientWith(name string) bool {
	return name != "" && toolNameKey(w.ToolProficiency) == toolNameKey(name)
}

// CheckRequirements revalidates the saved tool and proficiency, at the start and
// again at every workday. owned holds the identities of the crafter's items.
func (d CraftDescriptor) CheckRequirements(workers []CraftWorker, owned []string) error {
	if d.Procedure == ProcedureScrollScribing {
		s, ok := ScribableSpellFor(d.Product.Identity)
		if !ok || len(workers) != 1 {
			return errors.New("a Spell Scroll has one scribe and one named spell")
		}
		return checkScribe(s, workers[0], owned, slices.Contains(d.Rulings, RulingAssignedTool))
	}
	if d.Procedure == ProcedureMagicCrafting {
		for _, w := range workers {
			if !w.Arcana {
				return fmt.Errorf("%s has no recorded Arcana proficiency", w.Name)
			}
		}
		if d.Product.Identity == MagicDetectionWandIdentity && (len(workers) == 0 || !workers[0].PreparedDetectMagic) {
			return fmt.Errorf("the crafter must have Detect Magic prepared as a Cleric spell")
		}
	}
	if d.Tool == "" {
		return nil
	}
	if !slices.Contains(owned, d.Tool) {
		return fmt.Errorf("the crafter does not carry %s", d.ToolName)
	}
	for _, w := range workers {
		if !w.ProficientWith(d.ToolName) {
			return fmt.Errorf("%s has no recorded proficiency with %s", w.Name, d.ToolName)
		}
	}
	return nil
}

// CraftLedger is one saved project.
type CraftLedger struct {
	Descriptor CraftDescriptor
	StartedDay int
	// Workdays are the campaign days recorded, one per workday.
	Workdays  []int
	Completed bool
}

// CheckWorkday checks one more workday against the clock's current campaign day.
// busy names the participants who already worked that day on any project. A
// workday before the start day is refused, so a new project cannot be filled
// from days that passed before it.
func (l CraftLedger) CheckWorkday(day, hours, today int, busy []string) error {
	switch {
	case l.Completed || len(l.Workdays) >= l.Descriptor.Days:
		return errors.New("this project is already complete")
	case hours != CraftWorkdayHours:
		return fmt.Errorf("a workday is exactly %d hours", CraftWorkdayHours)
	case day < 1:
		return errors.New("name a campaign day")
	case day > today:
		return fmt.Errorf("the campaign clock has not reached day %d; it is day %d", day, today)
	case day < l.StartedDay:
		return fmt.Errorf("this project started on campaign day %d; earlier days cannot be recorded", l.StartedDay)
	case len(busy) > 0:
		return fmt.Errorf("%s already recorded a workday on campaign day %d", strings.Join(busy, " and "), day)
	}
	return nil
}

// Completes reports whether the next workday is the last one required.
func (l CraftLedger) Completes() bool { return len(l.Workdays)+1 == l.Descriptor.Days }

// The typed GM rulings a project stores. A procedure names the kinds it accepts;
// the ledger stores them and infers none.
const (
	RulingMaterialAvailability     = "raw-material-availability"
	RulingAssignedTool             = "assigned-tool"
	RulingMaterialAmount           = "raw-material-amount"
	RulingDayCount                 = "day-count"
	RulingExtraAssistants          = "extra-assistants"
	RulingWorkdayWithoutComponents = "workday-without-components"
)

// CraftRulingValue is the typed value of one ruling kind: a flag, a whole number
// or a tool identity.
type CraftRulingValue struct {
	Flag   bool
	Number int64
	Tool   string
}

// ParseCraftRuling strictly reads one ruling value.
func ParseCraftRuling(kind string, raw json.RawMessage) (CraftRulingValue, error) {
	var out CraftRulingValue
	decode := func(into any) error {
		d := json.NewDecoder(bytes.NewReader(raw))
		if string(bytes.TrimSpace(raw)) == "null" || d.Decode(into) != nil || d.Decode(new(any)) != io.EOF {
			return fmt.Errorf("the %s ruling has an invalid value", kind)
		}
		return nil
	}
	number := func(maximum int64) error {
		if err := decode(&out.Number); err != nil {
			return err
		}
		if out.Number < 1 || out.Number > maximum {
			return fmt.Errorf("the %s ruling is a whole number from 1 to %d", kind, maximum)
		}
		return nil
	}
	var err error
	switch kind {
	case RulingMaterialAvailability, RulingWorkdayWithoutComponents:
		err = decode(&out.Flag)
	case RulingMaterialAmount:
		err = number(MaxCoinPriceCP)
	case RulingDayCount:
		err = number(MaxCraftDays)
	case RulingExtraAssistants:
		err = number(MaxCraftAssistants - 1)
	case RulingAssignedTool:
		if err = decode(&out.Tool); err == nil {
			if listing, listErr := EquipmentListingFor(out.Tool); listErr != nil || listing.Category != "tool" {
				err = errors.New("the assigned-tool ruling names a catalogued tool")
			}
		}
	default:
		err = fmt.Errorf("unknown ruling kind %q", kind)
	}
	return out, err
}

// DescribeCraftRuling writes a ruling for the GM and, once disclosed, for the
// public history.
func DescribeCraftRuling(kind string, v CraftRulingValue) string {
	yes := func(a, b string) string {
		if v.Flag {
			return a
		}
		return b
	}
	switch kind {
	case RulingMaterialAvailability:
		return yes("appropriate raw materials are available", "appropriate raw materials are not available")
	case RulingWorkdayWithoutComponents:
		return yes("a workday without components counts", "a workday without components does not count")
	case RulingMaterialAmount:
		return "the raw materials are worth " + FormatCoinValue(v.Number)
	case RulingDayCount:
		return fmt.Sprintf("the project takes %d workdays", v.Number)
	case RulingExtraAssistants:
		return fmt.Sprintf("%d more assistants than normal may help", v.Number)
	case RulingAssignedTool:
		name := v.Tool
		if listing, err := EquipmentListingFor(v.Tool); err == nil {
			name = listing.Name
		}
		return name + " is the assigned tool"
	}
	return kind
}

// CraftProposal is one proposed start. Owned holds the identities of the
// crafter's items, and Rulings the open rulings of the kinds the procedure
// accepts.
type CraftProposal struct {
	Product string
	// Workers are the crafter first, then the assistants.
	Workers []CraftWorker
	Owned   []string
	Rulings map[string]CraftRulingValue
}

// CraftRefusal is a rule's reason a project cannot start.
type CraftRefusal string

func (r CraftRefusal) Error() string { return string(r) }

func refuseCraft(format string, args ...any) error { return CraftRefusal(fmt.Sprintf(format, args...)) }

// CraftOffering is one product a procedure makes.
type CraftOffering struct{ Identity, Name string }

// CraftProcedure is one qualified procedure.
type CraftProcedure struct {
	ID       string
	Products []CraftOffering
	// Tools are the tool variants the procedure reads.
	Tools []string
	// Assistants reports whether another character can help.
	Assistants  bool
	RulingKinds []string
	// Describe validates a proposal. A CraftRefusal says why it cannot start;
	// any other error is a fault.
	Describe func(CraftProposal) (CraftDescriptor, error)
}

// CraftProcedureFor returns the procedure that makes product.
func CraftProcedureFor(procedures []CraftProcedure, product string) (CraftProcedure, bool) {
	for _, p := range procedures {
		if slices.ContainsFunc(p.Products, func(o CraftOffering) bool { return o.Identity == product }) {
			return p, true
		}
	}
	return CraftProcedure{}, false
}

// UnqualifiedCraftReason is why any other product cannot be made.
const UnqualifiedCraftReason = "Only the named qualified crafting products can be made. Other nonmagical Craft entries belong to the Craft roster spike (#2121); other magic items belong to the magic-item coverage spike (#2123)."

// SheetCraftOption is one product the character could start.
type SheetCraftOption struct {
	Product string `json:"product"`
	Name    string `json:"name"`
	// Unavailable says why a project cannot start now without assistants.
	Unavailable string `json:"unavailable,omitempty"`
	// CostCP and Days describe a start without assistants. Days is zero while
	// an undisclosed ruling sets it.
	CostCP int64 `json:"cost_cp,omitempty"`
	Days   int   `json:"days,omitempty"`
	// Assistants reports whether the procedure takes any.
	Assistants bool `json:"assistants,omitempty"`
}

// SheetCraftProject is one of the character's projects.
type SheetCraftProject struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Procedure    string   `json:"procedure"`
	Participants []string `json:"participants"`
	StartedDay   int      `json:"started_day"`
	Workdays     []int    `json:"workdays"`
	// RequiredDays is zero while an undisclosed ruling sets the day count.
	RequiredDays int  `json:"required_days,omitempty"`
	Completed    bool `json:"completed"`
}

// SheetCraftAssistant is another character who could be named as a helper.
type SheetCraftAssistant struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// SheetCraftRuling is a ruling the GM has disclosed.
type SheetCraftRuling struct {
	Product string `json:"product"`
	Text    string `json:"text"`
}

// SheetCrafting is the owner-only crafting state on the character sheet.
type SheetCrafting struct {
	// Day is the campaign clock's current day.
	Day        int                   `json:"day"`
	Options    []SheetCraftOption    `json:"options"`
	Projects   []SheetCraftProject   `json:"projects"`
	Assistants []SheetCraftAssistant `json:"assistants,omitempty"`
	Rulings    []SheetCraftRuling    `json:"rulings,omitempty"`
}

// CraftReceipt is the public history of one workday. It holds no inventory,
// cost, day count or ruling.
type CraftReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	Reason       string `json:"reason"`
	Item         string `json:"item"`
	// Day is the campaign day worked and Hours what each participant recorded.
	Day          int      `json:"day"`
	Hours        int      `json:"hours"`
	Participants []string `json:"participants"`
	// Completed reports that this workday created the item.
	Completed bool     `json:"completed"`
	SourceIDs []string `json:"source_ids"`
}
