package srd521

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
)

// AuthoredBackground is GM content, never a player grant or a replacement
// for a printed record. Adapted from SRD 5.2.1 pp. 83, 192–193 (see Attribution).
// Tool and items use exact catalogue variant IDs. Feat subchoices stay with
// the feat owner. No price, proficiency source or ability adjustment is input.
type AuthoredBackground struct {
	Name      string           `json:"name"`
	Abilities []string         `json:"abilities"`
	Feat      string           `json:"feat"`
	Skills    []string         `json:"skills"`
	Tool      string           `json:"tool"`
	Items     []BackgroundItem `json:"items"`
	Gold      int              `json:"gold"`
}
type BackgroundItem struct {
	Identity string `json:"identity"`
	Quantity int    `json:"quantity"`
}

var ErrAuthoredBackground = errors.New("invalid authored background")

func (b AuthoredBackground) Validate() error {
	_, err := b.equipment()
	return err
}

func (b AuthoredBackground) equipment() (EquipmentPackage, error) {
	var empty EquipmentPackage
	if b.Name == "" || strings.TrimSpace(b.Name) != b.Name || strings.IndexFunc(b.Name, unicode.IsControl) >= 0 || len(b.Abilities) != 3 || len(b.Skills) != 2 || b.Skills[0] == b.Skills[1] || !isSkilledSkill(b.Skills[0]) || !isSkilledSkill(b.Skills[1]) || b.Gold < 0 || b.Gold > 50 {
		return empty, ErrAuthoredBackground
	}
	for i, a := range b.Abilities {
		if !slices.Contains(abilityNames, a) || slices.Contains(b.Abilities[:i], a) {
			return empty, ErrAuthoredBackground
		}
	}
	feat, ok := featByID(b.Feat)
	tool, err := EquipmentListingFor(b.Tool)
	if !ok || feat.category != FeatOrigin || err != nil || tool.Category != "tool" {
		return empty, ErrAuthoredBackground
	}
	pack := EquipmentPackage{ID: EquipmentPackageA, Gold: b.Gold}
	remaining := int64(50-b.Gold) * GoldValueCP
	for _, item := range b.Items {
		l, err := EquipmentListingFor(item.Identity)
		if err != nil || l.PriceCP <= 0 || item.Quantity <= 0 || int64(item.Quantity) > remaining/l.PriceCP {
			return empty, ErrAuthoredBackground
		}
		switch l.Category {
		case "weapon":
			if l.proficiency != "simple" {
				return empty, ErrAuthoredBackground
			}
		case "tool", "adventuring-gear":
		default:
			return empty, ErrAuthoredBackground
		}
		remaining -= int64(item.Quantity) * l.PriceCP
		id := strings.TrimSuffix(strings.TrimPrefix(l.Identity, "srd-5.2.1:content/items/"), "/variant/standard")
		pack.Items = append(pack.Items, grant(id, l.Name, l.ItemType(), item.Quantity))
	}
	if remaining != 0 {
		return empty, ErrAuthoredBackground
	}
	return pack, nil
}

// Scores uses the same assignment and cap checks as a printed background.
func (b AuthoredBackground) Scores(a AbilityRecord) (map[string]int, error) {
	if b.Validate() != nil || a.Background != "" {
		return nil, ErrAuthoredBackground
	}
	return a.scoresFor([3]string(b.Abilities))
}

// CampaignBackground is an isolated pre-adjustment build. The assigned
// scores and any dice are trusted fixture inputs. Only the selected immutable
// publication is retained on confirmation.
type CampaignBackground struct {
	Assignment AbilityRecord       `json:"assignment"`
	Version    string              `json:"version,omitempty"`
	Definition *AuthoredBackground `json:"definition,omitempty"`
}

func (c CampaignBackground) source() string {
	return subclassCatalogue + "campaign-background/" + c.Version
}

func (c CampaignBackground) resolve(entry string) (BackgroundPackage, map[string]int, string, error) {
	invalid := func() (BackgroundPackage, map[string]int, string, error) {
		return BackgroundPackage{}, nil, "", ErrAuthoredBackground
	}
	d := c.Definition
	if d == nil || c.Version == "" {
		return invalid()
	}
	suffix, ok := strings.CutPrefix(entry, "background/gm/"+c.Version+"/")
	if !ok || len(suffix) != 5 || suffix[1] != '/' {
		return invalid()
	}
	option := suffix[:1]
	pack, err := d.equipment()
	if err != nil {
		return invalid()
	}
	switch option {
	case EquipmentPackageA:
	case EquipmentPackageB:
		pack = EquipmentPackage{ID: option, Gold: 50}
	default:
		return invalid()
	}
	a := c.Assignment
	a.Increases = map[string]int{}
	var labels []string
	for i, name := range d.Abilities {
		n := int(suffix[2+i]) - '0'
		if n != 0 {
			a.Increases[name] = n
			labels = append(labels, fmt.Sprintf("%s +%d", name, n))
		}
	}
	scores, err := a.scoresFor([3]string(d.Abilities))
	if err != nil {
		return invalid()
	}
	tool, _ := EquipmentListingFor(d.Tool)
	id := strings.TrimSuffix(strings.TrimPrefix(d.Tool, "srd-5.2.1:content/items/"), "/variant/standard")
	grants := []CreationGrant{}
	for _, skill := range d.Skills {
		grants = append(grants, CreationGrant{"skill", skill, SkillFromBackground, c.source()})
	}
	grants = append(grants, CreationGrant{"tool", id, SkillFromBackground, c.source()})
	label := fmt.Sprintf("%s %s: %s. %s. Skills: %s. Tool: %s. Feat: %s.", d.Name, strings.ToUpper(option), pack.Summary(), strings.Join(labels, ", "), strings.Join(d.Skills, ", "), tool.Name, proficiencyName(d.Feat))
	return BackgroundPackage{Background: "campaign", Feat: d.Feat, Proficiencies: grants, Equipment: pack}, scores, label, nil
}

func (c CampaignBackground) Options() []CreationChoice {
	var out []CreationChoice
	for _, o := range []string{"a", "b"} {
		for _, n := range []string{"111", "210", "201", "120", "021", "102", "012"} {
			entry := "background/gm/" + c.Version + "/" + o + "/" + n
			if _, _, label, err := c.resolve(entry); err == nil {
				out = append(out, CreationChoice{Kind: ChooseOrigin, EntryID: entry, Label: label})
			}
		}
	}
	return out
}

func (b *Build) PendingCampaignBackground() *CampaignBackground {
	if b == nil || b.FeatSelection == nil {
		return nil
	}
	f := b.FeatSelection
	if !f.Entitled || f.Profile != FeatSelectionFixtureProfile || f.BackgroundChoice == nil || f.BackgroundChoice.Entry != "" || !f.backgroundValid(1) {
		return nil
	}
	return f.BackgroundChoice.Campaign
}

func (b *Build) SelectCampaignBackground(entry string, published CampaignBackground) (EquipmentPackage, int, error) {
	c := b.PendingCampaignBackground()
	if c == nil || !maps.Equal(c.Assignment.Base, b.Abilities) {
		return EquipmentPackage{}, 0, ErrAuthoredBackground
	}
	published.Assignment = c.Assignment
	p, scores, _, err := published.resolve(entry)
	if err != nil {
		return EquipmentPackage{}, 0, err
	}
	f := b.FeatSelection
	*c = published
	f.Background = p.Background
	f.BackgroundChoice.Entry = entry
	f.BackgroundChoice.Grants = p.Proficiencies
	if p.Feat != "magic-initiate" && p.Feat != "skilled" {
		f.Feats = []SelectedFeat{{Grant: "background", Feat: p.Feat}}
	}
	delta := abilityModifier(scores["constitution"]) - abilityModifier(b.Abilities["constitution"])
	b.Abilities = scores
	return p.Equipment, delta, nil
}
