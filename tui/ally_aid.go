package tui

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const allyAidUsage = "Use /ally-aid medicine [ALLY-ID], /ally-aid own-potion [ALLY-ID] for a potion that a companion carries, or /ally-aid potion POTION-ID [ALLY-ID]. Use /ally-aid potion alone to list your purchased potions. Omit ally to list known helping allies."

func parseAllyAid(args []string) (entry string, target uuid.UUID, valid bool) {
	if len(args) == 0 {
		return "", uuid.Nil, false
	}
	switch args[0] {
	case srd521.AllyAidMedicine, srd521.AllyAidOwnPotion:
		entry, args = args[0], args[1:]
	case "potion":
		if len(args) < 2 {
			return "", uuid.Nil, false
		}
		potion, err := uuid.Parse(args[1])
		if err != nil || potion == uuid.Nil || args[1] != potion.String() {
			return "", uuid.Nil, false
		}
		entry, args = potion.String(), args[2:]
	default:
		return "", uuid.Nil, false
	}
	if len(args) == 0 {
		return entry, uuid.Nil, true
	}
	if len(args) == 1 {
		id, err := uuid.Parse(args[0])
		if err == nil && id != uuid.Nil && args[0] == id.String() {
			return entry, id, true
		}
	}
	return "", uuid.Nil, false
}

type potionAidDiscovery struct {
	campaign uuid.UUID
	items    []game.PotionHelperPotion
	found    bool
}

type potionAidEngine interface {
	ListPotionHelpers(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*game.PotionHelperScene, error)
	RulingScene(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*game.RulingScene, error)
}

// inspectPotionAid is deliberately read-only. The native per-item aid preview,
// not the GM's authoring picker, decides which helpers can actually act.
func inspectPotionAid(ctx context.Context, reader potionAidEngine, campaign, owner uuid.UUID) potionAidDiscovery {
	result := potionAidDiscovery{campaign: campaign}
	if owner == uuid.Nil {
		return result
	}
	actor, named := engine.ActorFromContext(ctx)
	if !named {
		scene, err := reader.RulingScene(ctx, campaign, owner, uuid.Nil)
		if err != nil || scene == nil {
			return result
		}
		actor = scene.Actor
	}
	if actor == uuid.Nil {
		return result
	}
	known, err := reader.ListPotionHelpers(ctx, campaign, owner, actor)
	if err != nil || known == nil || known.ActorID != actor || known.LocationID == uuid.Nil {
		return result
	}
	result.found = true
	seen := map[uuid.UUID]bool{}
	for _, p := range known.Potions {
		label := strings.TrimSpace(p.Name)
		if p.ID == uuid.Nil || seen[p.ID] || label == "" || strings.IndexFunc(label, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
			continue
		}
		seen[p.ID] = true
		result.items = append(result.items, game.PotionHelperPotion{ID: p.ID, Name: label})
	}
	return result
}

func (a *App) showPotionAid(result potionAidDiscovery) {
	if !result.found {
		a.systemSay("Purchased potion discovery is unavailable for this character.")
		return
	}
	if len(result.items) == 0 {
		a.systemSay("No eligible purchased Potion of Healing is known for this character.")
		return
	}
	var text strings.Builder
	for _, p := range result.items {
		fmt.Fprintf(&text, "%s (%s). ", p.Name, p.ID)
	}
	text.WriteString("Use /ally-aid potion POTION-ID to list authorized helpers, then choose one by ID. No aid has been performed.")
	a.systemSay(text.String())
}
