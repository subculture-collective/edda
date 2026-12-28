package inventory

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/tui/msgs"
)

// Compile-time checks: *Model must satisfy tea.Model and the sub-model
// interface (tea.Model + SetSize) expected by the Router. Importing the parent
// tui package here would create a cycle, so the interface is inlined.
var _ tea.Model = (*Model)(nil)
var _ interface {
	tea.Model
	SetSize(width, height int)
} = (*Model)(nil)

func TestNewReturnsModel(t *testing.T) {
	m := New()
	if m.width != 0 || m.height != 0 {
		t.Fatal("expected zero dimensions on a freshly created model")
	}
}

func TestSetSizeUpdatesDimensions(t *testing.T) {
	m := New()
	m.SetSize(80, 24)
	if m.width != 80 || m.height != 24 {
		t.Fatalf("expected 80x24, got %dx%d", m.width, m.height)
	}
}

func TestInitReturnsNil(t *testing.T) {
	m := New()
	if m.Init() != nil {
		t.Fatal("Init() should return nil")
	}
}

func TestEscEmitsNavigateBackMsg(t *testing.T) {
	m := New()
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("expected a command on Esc, got nil")
	}
	msg := cmd()
	if _, ok := msg.(msgs.NavigateBackMsg); !ok {
		t.Fatalf("expected NavigateBackMsg, got %T", msg)
	}
}

func TestOtherKeyReturnsNoCmd(t *testing.T) {
	m := New()
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Fatal("expected no command for non-Esc keys")
	}
}

func TestViewContainsInventoryHeader(t *testing.T) {
	m := New()
	m.SetSize(80, 24)
	got := m.View()
	if !strings.Contains(got, "Inventory") {
		t.Fatalf("expected View to contain %q, got:\n%s", "Inventory", got)
	}
}

func TestViewContainsEscHint(t *testing.T) {
	m := New()
	m.SetSize(80, 24)
	got := m.View()
	if !strings.Contains(got, "Esc") {
		t.Fatalf("expected View to contain Esc key hint, got:\n%s", got)
	}
}

func TestViewListsItemsEquippedThenRarestThenByName(t *testing.T) {
	m := New()
	m.SetSize(100, 100)
	m.Show([]domain.Item{
		{Name: "Rope", ItemType: domain.ItemTypeMisc, Rarity: "common", Quantity: 1},
		{Name: "Javelin", ItemType: domain.ItemTypeWeapon, Rarity: "common", Quantity: 8},
		{Name: "Moon Charm", ItemType: domain.ItemTypeMisc, Rarity: "Rare", Quantity: 1, Description: "Cold to the touch"},
		{Name: "Shield", ItemType: domain.ItemTypeArmor, Rarity: "common", Quantity: 1, Equipped: true},
	})
	view := m.View()
	order := []string{"Shield", "Moon Charm", "Cold to the touch", "Javelin ×8", "Rope"}
	last := -1
	for _, text := range order {
		at := strings.Index(view, text)
		if at <= last {
			t.Fatalf("want %v in order, %q is out of place:\n%s", order, text, view)
		}
		last = at
	}
	for _, text := range []string{"armor · common · equipped", "misc · Rare"} {
		if !strings.Contains(view, text) {
			t.Errorf("the inventory does not show %q:\n%s", text, view)
		}
	}
	if strings.Contains(view, "No items yet") || strings.Contains(view, "×1") {
		t.Errorf("unexpected text:\n%s", view)
	}
}

func TestViewSaysWhenThereAreNoItems(t *testing.T) {
	m := New()
	m.SetSize(80, 24)
	if view := m.View(); strings.Contains(view, "No items") {
		t.Fatalf("an unread inventory is called empty:\n%s", view)
	}
	m.Show(nil)
	if view := m.View(); !strings.Contains(view, "No items yet") {
		t.Fatalf("want %q:\n%s", "No items yet", view)
	}
}

// Bought magic items carry catalogue rarities, which must not sort below Common.
func TestRarityRankKnowsCatalogueRarities(t *testing.T) {
	order := []string{"common", "uncommon", "rare", "very-rare", "legendary", "artifact"}
	for i := 1; i < len(order); i++ {
		if rarityRank(order[i]) <= rarityRank(order[i-1]) {
			t.Errorf("%q does not rank above %q", order[i], order[i-1])
		}
	}
}

func TestPlayerProperties(t *testing.T) {
	m := New()
	m.Show([]domain.Item{{Name: "Wand", Quantity: 1, Properties: []byte(`{"srd521_id":"wand-of-magic-missiles","srd521_charges":5,"srd521_recharged":1,"range":{"feet":120},"label":"\u001b[2J"}`)}})
	v := m.View()
	if !strings.Contains(v, "feet") || !strings.Contains(v, "120") || strings.Contains(v, "srd521_charges") || strings.Contains(v, "srd521_recharged") || strings.Contains(v, "\x1b[2J") {
		t.Fatal(v)
	}
}

func TestMagicItemHints(t *testing.T) {
	id, owner := uuid.New(), uuid.New()
	for _, c := range []struct {
		properties string
		kind       domain.ItemType
		want       []string
	}{
		{`{"srd521_id":"cloak-of-protection"}`, domain.ItemTypeMisc, []string{"Cloak of Protection: +1 to Armor Class", "/attune " + id.String()}},
		{`{"srd521_id":"ring-of-jumping","srd521_attuned":true}`, domain.ItemTypeMisc, []string{"/unattune " + id.String(), "/item " + id.String()}},
		{`{"srd521_id":"potion-of-healing","srd521_item":"srd-5.2.1:content/items/potion-of-healing/variant/superior"}`, domain.ItemTypeConsumable, []string{"/drink " + id.String(), "8d4 + 8"}},
		{`{"srd521_id":"longsword","srd521_item":"srd-5.2.1:content/items/weapon-1-2-or-3/variant/plus-1"}`, domain.ItemTypeWeapon, []string{"+1 Longsword: +1 to attack and damage rolls"}},
	} {
		text := strings.Join(itemLines(domain.Item{ID: id, PlayerCharacterID: &owner, Quantity: 1, ItemType: c.kind, Name: "Item", Properties: []byte(c.properties)}), "\n")
		for _, want := range c.want {
			if !strings.Contains(text, want) {
				t.Errorf("%s: no %q in\n%s", c.properties, want, text)
			}
		}
	}
}

func TestBasicPotionAllyAidHintRequiresOwnedStock(t *testing.T) {
	id, owner := uuid.New(), uuid.New()
	basic := domain.Item{ID: id, PlayerCharacterID: &owner, Quantity: 1, ItemType: domain.ItemTypeConsumable,
		Name: "Potion of Healing", Properties: []byte(`{"srd521_id":"potion-of-healing"}`)}
	hint := "/ally-aid potion " + id.String()
	if !strings.Contains(strings.Join(itemLines(basic), "\n"), hint) {
		t.Fatal("active owned basic potion is missing its real action address")
	}
	for _, modify := range []func(*domain.Item){
		func(it *domain.Item) { it.PlayerCharacterID = nil },
		func(it *domain.Item) { it.Quantity = 0 },
		func(it *domain.Item) { it.ItemType = domain.ItemTypeMisc },
		func(it *domain.Item) { it.Properties = []byte(`{"srd521_id":"potion-of-superior-healing"}`) },
		func(it *domain.Item) { it.Properties = nil },
	} {
		it := basic
		modify(&it)
		if strings.Contains(strings.Join(itemLines(it), "\n"), hint) {
			t.Fatalf("unsupported row displays action address: %+v", it)
		}
	}
}

func TestPurchasedSignalWhistleAddressFromPrivateInventory(t *testing.T) {
	id, owner := uuid.New(), uuid.New()
	item := domain.Item{ID: id, PlayerCharacterID: &owner, Quantity: 1, ItemType: domain.ItemTypeMisc, Rarity: "common",
		Name: "Signal Whistle", Properties: []byte(`{"srd521_item":"srd-5.2.1:content/items/signal-whistle/variant/standard"}`)}
	hint := "/item " + id.String() + " previews blowing this Signal Whistle if eligible."
	if !strings.Contains(strings.Join(itemLines(item), "\n"), hint) {
		t.Fatal("missing native action address")
	}
	for _, modify := range []func(*domain.Item){
		func(it *domain.Item) { it.PlayerCharacterID = nil },
		func(it *domain.Item) { it.Quantity = 0 },
		func(it *domain.Item) { it.Equipped = true },
		func(it *domain.Item) { it.Properties = []byte(`{"srd521_id":"signal-whistle"}`) },
	} {
		copy := item
		modify(&copy)
		if strings.Contains(strings.Join(itemLines(copy), "\n"), hint) {
			t.Fatal("unsupported row displays the canonical action address")
		}
	}
}

// A scroll its owner can't cast from names the command that says why.
func TestSpellScrollAddresses(t *testing.T) {
	id := uuid.New()
	item := domain.Item{ID: id, Quantity: 1, Name: "Spell Scroll", Properties: []byte(`{"srd521_id":"spell-scroll","srd521_scroll":{"spell":"sanctuary","level":1}}`)}
	if lines := strings.Join(itemLines(item), "\n"); !strings.Contains(lines, "/spell scroll:"+id.String()+" shows its save DC and attack bonus, and why you can't cast it.") {
		t.Errorf("no command:\n%s", lines)
	}
}

// A scroll the character can cast from names its command, its level and its
// options, and not the line of a scroll nobody casts from.
func TestSpellScrollCastLines(t *testing.T) {
	id := uuid.New()
	item := domain.Item{ID: id, Quantity: 1, Name: "Spell Scroll of Fireball", Properties: []byte(`{"srd521_id":"spell-scroll","srd521_scroll":{"spell":"sacred-flame","level":0}}`)}
	address := "/spell scroll:" + id.String()
	for want, cast := range map[string]domain.ItemCastOption{
		"/fight shield scroll:" + id.String() + " casts Shield at level 1 with no spell slot":                     {ID: "shield", Label: "Shield", Level: 1},
		"/fight counterspell scroll:" + id.String() + " casts Counterspell at level 4 with no spell slot":         {ID: "counterspell", Label: "Counterspell", Level: 4},
		"/fight rebuke scroll:" + id.String() + " casts Hellish Rebuke at level 1 with no spell slot":             {ID: "hellish-rebuke", Label: "Hellish Rebuke", Level: 1},
		"/weapon-attack WEAPON-ID true-strike-normal+scroll:" + id.String() + " casts True Strike":                {ID: "true-strike", Label: "True Strike"},
		address + " casts Fireball at level 3 with no spell slot.":                                                {Label: "Fireball", Level: 3},
		address + " casts Sacred Flame with no spell slot.":                                                       {Label: "Sacred Flame"},
		address + ":<option> casts Blindness/Deafness at level 2 with no spell slot. Options: blinded, deafened.": {Label: "Blindness/Deafness", Level: 2, Options: []string{"blinded", "deafened"}, Required: true},
	} {
		item.Casts = []domain.ItemCastOption{cast}
		if lines := strings.Join(itemLines(item), "\n"); !strings.Contains(lines, want) || strings.Contains(lines, "why you can't cast it") {
			t.Errorf("missing %q:\n%s", want, lines)
		}
	}
}

// #2357 I23: a charged wand names its charges to whoever is attuned to it, a
// command for each of its spells, and the levels more charges buy.
func TestChargedWandLines(t *testing.T) {
	id := uuid.New()
	item := domain.Item{ID: id, Quantity: 1, Equipped: true, Name: "Wand", Casts: []domain.ItemCastOption{
		{ID: "fireball", Label: "Fireball", Level: 3, Levels: []int{3, 4, 5}},
		{ID: "command", Label: "Command", Level: 1, Options: []string{"flee", "grovel"}, Required: true},
		{ID: "wand-of-paralysis", Label: "Paralyzing Ray"},
	}}
	lines := func(properties string) string {
		item.Properties = []byte(properties)
		return strings.Join(itemLines(item), "\n")
	}
	address := "/spell item:" + id.String()
	attuned := lines(`{"srd521_id":"wand-of-fireballs","srd521_attuned":true,"srd521_charges":4}`)
	for _, want := range []string{
		"4 of 7 charges left.",
		address + ":fireball casts Fireball at level 3 with no spell slot. Add slot=4 to slot=5 for a higher level: one more charge each.",
		address + ":command:<option> casts Command at level 1 with no spell slot. Options: flee, grovel.",
		address + ":wand-of-paralysis uses its Paralyzing Ray.",
	} {
		if !strings.Contains(attuned, want) {
			t.Errorf("missing %q:\n%s", want, attuned)
		}
	}
	if found := lines(`{"srd521_id":"wand-of-fireballs","srd521_charges":4}`); strings.Contains(found, "charges left") {
		t.Errorf("an unattuned wand told its charges:\n%s", found)
	}
}

// A scroll a Wizard can copy names the command and what it takes.
// TestManySpellsShareOneLine lists the spells of a Hat of Many Spells together, and says
// what a carpet and a ring that stores spells take.
func TestManySpellsShareOneLine(t *testing.T) {
	id := uuid.New()
	item := domain.Item{ID: id, PlayerCharacterID: &id, Quantity: 1, Equipped: true, Name: "Hat", Properties: []byte(`{"srd521_id":"hat-of-many-spells","srd521_attuned":true}`)}
	for i := range manyCasts + 1 {
		item.Casts = append(item.Casts, domain.ItemCastOption{ID: fmt.Sprintf("spell-%d", i), Label: "Spell", Level: 1})
	}
	view := strings.Join(itemLines(item), "\n")
	if want := "/spell item:" + id.String() + ":SPELL takes one of these: spell-0, spell-1, "; !strings.Contains(view, want) || strings.Count(view, "/spell item:") != 1 {
		t.Fatalf("missing %q:\n%s", want, view)
	}
	for properties, want := range map[string]string{
		`{"srd521_id":"carpet-of-flying"}`:                            "/item " + id.String() + " uses it. Add laden when more than ",
		`{"srd521_id":"ring-of-spell-storing","srd521_attuned":true}`: "/spell SPELL slot=1 into=" + id.String() + " casts one of your spells into it, with a slot of level 1 to 5.",
	} {
		item := domain.Item{ID: id, PlayerCharacterID: &id, Quantity: 1, Equipped: true, Name: "Item", Properties: []byte(properties)}
		if view := strings.Join(itemLines(item), "\n"); !strings.Contains(view, want) {
			t.Errorf("missing %q:\n%s", want, view)
		}
	}
}

func TestSpellbookCopyLine(t *testing.T) {
	id := uuid.New()
	item := domain.Item{ID: id, Quantity: 1, Name: "Spell Scroll of Fireball", Properties: []byte(`{"srd521_id":"spell-scroll","srd521_scroll":{"spell":"fireball","level":3}}`)}
	if lines := strings.Join(itemLines(item), "\n"); strings.Contains(lines, "/copy-spell") {
		t.Errorf("offered a copy the server didn't:\n%s", lines)
	}
	item.SpellbookCopy = "copies Fireball into your spellbook: 6 hours, 150 GP, Arcana DC 13"
	want := "/copy-spell " + id.String() + " copies Fireball into your spellbook: 6 hours, 150 GP, Arcana DC 13."
	if lines := strings.Join(itemLines(item), "\n"); !strings.Contains(lines, want) {
		t.Errorf("missing %q:\n%s", want, lines)
	}
}

func TestSpellbookWorkLines(t *testing.T) {
	item := domain.Item{ID: uuid.New(), Quantity: 1, Name: "Spellbook (copy)", Properties: []byte(`{"srd521_id":"spellbook"}`),
		BookWork: []string{"Holds Sleep.", "/copy-spell ID=SPELL,SPELL to copy more spells into it: shield (1 hour, 10 GP)."}}
	lines := strings.Join(itemLines(item), "\n")
	for _, want := range item.BookWork {
		if !strings.Contains(lines, want) {
			t.Errorf("missing %q:\n%s", want, lines)
		}
	}
}
