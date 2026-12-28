// Package inventory provides the inventory view for the TUI. It lists what the
// current character carries.
package inventory

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/msgs"
	"git.subcult.tv/subculture-collective/edda/tui/scrollbox"
	"git.subcult.tv/subculture-collective/edda/tui/styles"
)

// Model is the Bubble Tea model for the inventory view.
type Model struct {
	width, height int
	box           scrollbox.Model

	items  []domain.Item
	loaded bool
	notice string
}

// New returns an inventory Model that has nothing to show yet.
func New() Model {
	return Model{}
}

// Show replaces the list with items, in the web app's order: equipped first,
// then the rarest, then by name.
func (m *Model) Show(items []domain.Item) {
	items = slices.Clone(items)
	slices.SortStableFunc(items, func(a, b domain.Item) int {
		if a.Equipped != b.Equipped {
			if a.Equipped {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(rarityRank(b.Rarity), rarityRank(a.Rarity)),
			cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	m.items, m.loaded, m.notice = items, true, ""
}

// Notify says why the list is missing or may be out of date. Items that are
// already shown stay.
func (m *Model) Notify(notice string) { m.notice = notice }

func rarityRank(rarity string) int {
	// "very-rare" and "artifact" are catalogue rarities of bought magic items;
	// "epic" is the item tools' word.
	return slices.Index([]string{"common", "uncommon", "rare", "very-rare", "epic", "legendary", "artifact"}, strings.ToLower(rarity)) + 1
}

// SetSize updates the viewport dimensions.
func (m *Model) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd { return nil }

// Update implements tea.Model. Pressing Escape emits NavigateBackMsg so the
// parent App can return focus to the narrative view. Other messages scroll a
// list that does not fit.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "r":
			return m, func() tea.Msg { return msgs.RefreshRecordsMsg{} }
		case "esc":
			return m, func() tea.Msg { return msgs.NavigateBackMsg{} }
		}
	}
	return m, m.box.Update(msg, m.content(), m.width, m.height)
}

// View implements tea.Model and renders the inventory.
func (m Model) View() string {
	return m.box.View(m.content(), m.width, m.height)
}

// content renders everything inside the box.
func (m Model) content() string {
	lines := []string{styles.Header.Render("🎒 Inventory  ·  r refresh"), ""}
	if m.notice != "" {
		lines = append(lines, styles.SystemMessage.Render(m.notice))
	}
	switch {
	case !m.loaded:
	case len(m.items) == 0:
		lines = append(lines, styles.Muted.Render("No items yet."))
	default:
		for _, item := range m.items {
			lines = append(lines, itemLines(item)...)
		}
	}
	lines = append(lines, "", styles.Muted.Render("Press Esc to return to the narrative view."))
	return styles.JoinVertical(lines...)
}

// windowCast is the line of an item's spell that /spell doesn't cast: a
// Reaction spell of the fight's window, or True Strike's weapon attack.
func windowCast(item uuid.UUID, charged bool, cast domain.ItemCastOption) string {
	scroll := "scroll:" + item.String()
	if charged {
		scroll = "item:" + item.String()
	}
	switch cast.ID {
	case srd521.ShieldSpell:
		return fmt.Sprintf("/fight shield %s casts Shield at level %d with no spell slot, when a creature hits you.", scroll, cast.Level)
	case srd521.CounterspellSpell:
		return fmt.Sprintf("/fight counterspell %s casts Counterspell at level %d with no spell slot, when a creature casts a spell.", scroll, cast.Level)
	case srd521.HellishRebukeSpell:
		return fmt.Sprintf("/fight rebuke %s casts Hellish Rebuke at level %d with no spell slot, when a creature damages you.", scroll, cast.Level)
	case srd521.TrueStrikeSpell:
		return "/weapon-attack WEAPON-ID true-strike-normal+" + scroll + " casts True Strike with a weapon you hold. true-strike-radiant deals Radiant damage."
	}
	return ""
}

// manyCasts is how many spells of one item get a line of their own.
const manyCasts = 20

func itemLines(item domain.Item) []string {
	name := "◆ " + item.Name
	if item.Quantity != 1 {
		name += fmt.Sprintf(" ×%d", item.Quantity)
	}
	details := []string{string(item.ItemType)}
	if item.Rarity != "" {
		details = append(details, item.Rarity)
	}
	if item.Equipped {
		details = append(details, "equipped")
	}
	lines := []string{styles.SubHeader.Render(name) + styles.Muted.Render("  "+strings.Join(details, " · "))}
	fields := game.PlayerItemProperties(item.Properties)
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		value, err := json.Marshal(fields[key])
		if err == nil {
			lines = append(lines, styles.Body.Render("  "+strconv.Quote(key)+": "+string(value)))
		}
	}
	magic, isMagic := srd521.ReadMagicItem(item.Properties)
	isMagic = isMagic && magic.Playable()
	if isMagic {
		lines = append(lines, styles.Body.Render("  "+magic.Name+": "+magic.Gives()+"."))
	}
	if _, room, _ := magic.Stores(); isMagic && room > 0 {
		lines = append(lines, styles.Body.Render(fmt.Sprintf("  /spell SPELL slot=1 into=%s casts one of your spells into it, with a slot of level 1 to %d.", item.ID, room)))
	}
	if charges, most := srd521.KnownCharges(item.Properties); charges != nil {
		lines = append(lines, styles.Body.Render(fmt.Sprintf("  %d of %d charges left.", *charges, most)))
	}
	if isMagic && magic.Family == srd521.MissileWandID {
		lines = append(lines, fmt.Sprintf("  /spell wand:%s:1 lists targets. Use 1, 2 or 3 charges.", item.ID))
	}
	charged := isMagic && magic.CastsSpells()
	casts := item.Casts
	if charged && len(casts) > manyCasts {
		// The Hat of Many Spells gives nearly every Wizard spell.
		ids := make([]string, len(casts))
		for i, cast := range casts {
			ids[i] = cast.ID
		}
		casts = nil
		lines = append(lines, styles.Body.Render("  /spell item:"+item.ID.String()+":SPELL takes one of these: "+strings.Join(ids, ", ")+"."))
	}
	for _, cast := range casts {
		if line := windowCast(item.ID, charged, cast); line != "" {
			lines = append(lines, styles.Body.Render("  "+line))
			continue
		}
		address := "  /spell scroll:" + item.ID.String()
		if charged {
			address = "  /spell item:" + item.ID.String() + ":" + cast.ID
		}
		if cast.Required {
			address += ":<option>"
		}
		line := address + " casts " + cast.Label + " with no spell slot."
		if cast.Level > 0 {
			line = fmt.Sprintf("%s casts %s at level %d with no spell slot.", address, cast.Label, cast.Level)
		}
		if srd521.IsItemPower(cast.ID) {
			line = address + " uses its " + cast.Label + "."
		}
		if len(cast.Levels) > 1 {
			line += fmt.Sprintf(" Add slot=%d to slot=%d for a higher level: one more charge each.", cast.Levels[1], cast.Levels[len(cast.Levels)-1])
		}
		if len(cast.Options) > 0 {
			line += " Options: " + strings.Join(cast.Options, ", ") + "."
		}
		lines = append(lines, styles.Body.Render(line))
	}
	if fields["srd521_id"] == srd521.SpellScrollID && item.ID != uuid.Nil && len(item.Casts) == 0 {
		lines = append(lines, styles.Body.Render("  /spell scroll:"+item.ID.String()+" shows its save DC and attack bonus, and why you can't cast it."))
	}
	if item.SpellbookCopy != "" {
		lines = append(lines, styles.Body.Render("  /copy-spell "+item.ID.String()+" "+item.SpellbookCopy+"."))
	}
	for _, line := range item.BookWork {
		lines = append(lines, styles.Body.Render("  "+line))
	}
	// These rows already come from the current actor's private inventory.
	owned := item.ID != uuid.Nil && item.PlayerCharacterID != nil && *item.PlayerCharacterID != uuid.Nil
	if potion, drink := srd521.ReadHealingPotion(item.Properties); owned && drink && item.Quantity > 0 && item.ItemType == domain.ItemTypeConsumable {
		lines = append(lines, styles.Body.Render("  /drink "+item.ID.String()))
		if !potion.Known() {
			lines = append(lines, styles.Body.Render("  /ally-aid potion "+item.ID.String()+" lists authorized helpers at 0 HP."))
		}
	}
	if owned && isMagic && magic.NeedsAttunement() {
		cmd := "/attune "
		if magic.Attuned {
			cmd = "/unattune "
		}
		lines = append(lines, styles.Body.Render("  "+cmd+item.ID.String()+" takes a Short Rest."))
	}
	if owned && isMagic && magic.Usable() {
		line := "  /item " + item.ID.String() + " uses it."
		if pounds := magic.HeavyLoad(); pounds > 0 {
			line += fmt.Sprintf(" Add laden when more than %d pounds are on it.", pounds)
		}
		lines = append(lines, styles.Body.Render(line))
	}
	if item.ID != uuid.Nil && item.PlayerCharacterID != nil && *item.PlayerCharacterID != uuid.Nil &&
		item.Quantity == 1 && !item.Equipped && item.ItemType == domain.ItemTypeMisc && item.Rarity == "common" &&
		fields["srd521_item"] == game.PurchasedSignalIdentity && fields["srd521_id"] == nil {
		lines = append(lines, styles.Body.Render("  /item "+item.ID.String()+" previews blowing this Signal Whistle if eligible."))
	}
	for i, label := range item.ToolTasks {
		lines = append(lines, styles.Body.Render(fmt.Sprintf("  /utilize %s %d — %s", item.ID, i+1, label)))
	}
	if item.CanChangeArmor {
		take, leave := "/don ", "/doff "
		if _, hand := srd521.ReadHandItem(item.Properties); hand {
			take, leave = "/hold ", "/stow "
		}
		cmd := take
		if item.Equipped {
			cmd = leave
		}
		lines = append(lines, styles.Body.Render("  "+cmd+item.ID.String()))
	}
	if item.CanConsult {
		lines = append(lines, styles.Body.Render("  /consult "+item.ID.String()))
	}
	if item.CanWrite {
		lines = append(lines, styles.Body.Render("  /write-pages "+item.ID.String()+" 1 (or 10)"))
	}
	if item.CanUnpack {
		lines = append(lines, styles.Body.Render("  /unpack "+item.ID.String()))
	}
	for _, trait := range item.ClothingTraits {
		lines = append(lines, styles.Body.Render("  "+strings.ReplaceAll(trait, "-", " ")))
	}
	if item.Description != "" {
		lines = append(lines, styles.Body.Render("  "+item.Description))
	}
	return lines
}
