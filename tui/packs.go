package tui

import (
	"context"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

const purchasedKitSuffix = ":purchased-healers-kit"

type packRequest struct {
	engine.PreparedAction
	campaign uuid.UUID
	// name is the command that previewed it, when the intent alone doesn't say.
	name string
}
type advancementEngine interface {
	PreviewAdvancement(context.Context, uuid.UUID, string) (*game.ActionPreview, error)
}
type weaponAttackEngine interface {
	PreviewWeaponAttack(context.Context, uuid.UUID, uuid.UUID, string) (*game.ActionPreview, error)
}
type toolEngine interface {
	PreviewTool(context.Context, uuid.UUID, uuid.UUID, int) (*game.ActionPreview, error)
}

func (r *packRequest) command() string {
	if r.name != "" {
		return r.name
	}
	if r.Intent.Kind == srd521.FeaturePactOfTheBlade {
		return "pact-blade"
	}
	if r.Intent.Kind == srd521.ItemUse && strings.HasSuffix(r.Intent.EntryID, game.DrinkGreaterPotionSuffix) {
		return "drink-greater-potion"
	}

	if r.Intent.Kind == srd521.FirstAid {
		return "first-aid"
	}
	if r.Intent.Kind == srd521.AllyAid {
		if strings.HasSuffix(r.Intent.EntryID, purchasedKitSuffix) {
			return "purchased-healers-kit"
		}
		if strings.HasSuffix(r.Intent.EntryID, game.HealersKitSuffix) {
			return "healers-kit"
		}
		return "ally-aid"
	}
	if strings.HasSuffix(r.Intent.EntryID, srd521.OilSquarePour) || strings.HasSuffix(r.Intent.EntryID, srd521.OilSquareIgnite) {
		return "oil-space"
	}
	if strings.HasSuffix(r.Intent.EntryID, ":eat") || strings.HasSuffix(r.Intent.EntryID, ":give") {
		return "berry"
	}
	if r.Intent.Kind == srd521.OilDouse {
		return "oil-douse"
	}
	if r.Intent.Kind == srd521.AmmoStoreAction || r.Intent.Kind == srd521.AmmoRecoverAction {
		return "ammo"
	}
	if srd521.IsEquipment(r.Intent.Kind) {
		return "equipment"
	}
	if r.Intent.Kind == srd521.ItemAttune || r.Intent.Kind == srd521.ItemUnattune {
		return "attune"
	}
	if r.Intent.Kind == srd521.ConsumableUse {
		return "drink"
	}
	if r.Intent.Kind == srd521.HeroicWarrior {
		return "heroic-warrior"
	}
	if r.Intent.Kind == combat.EncounterEndTurn {
		return "champion-end-turn"
	}
	if r.Intent.Kind == combat.EncounterUnarmed {
		return "unarmed"
	}
	if r.Intent.Kind == combat.EncounterChampionCriticalMove {
		return "champion-critical-move"
	}
	if r.Intent.Kind == combat.EncounterStart {
		return "champion-initiative"
	}
	if r.Intent.Kind == srd521.MartialAttack {
		return "weapon-attack"
	}
	if r.Intent.Kind == srd521.AdvanceLevel {
		return "advance"
	}
	if strings.HasSuffix(r.Intent.EntryID, game.InstantSummonsCrushSuffix) {
		return "crush-summons"
	}
	if strings.HasSuffix(r.Intent.EntryID, game.TinderboxFireSuffix) {
		return "tinderbox-fire"
	}
	if strings.Contains(r.Intent.EntryID, ":lamp-") {
		return "lamp"
	}
	if strings.HasSuffix(r.Intent.EntryID, ":consult") {
		return "consult"
	}
	if strings.Contains(r.Intent.EntryID, ":write-") {
		return "write-pages"
	}
	if strings.Contains(r.Intent.EntryID, ":utilize-") {
		return "utilize"
	}
	if r.Intent.Kind == srd521.ItemUse && uuid.Validate(r.Intent.EntryID) == nil {
		return "item"
	}
	return "unpack"
}

type packEngine interface {
	PreviewPack(context.Context, uuid.UUID, uuid.UUID) (*game.ActionPreview, error)
	ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error)
}
type weaponAttackPreparedMsg struct {
	packPreparedMsg
	target uuid.UUID
}
type packPreparedMsg struct {
	campaign uuid.UUID
	p        *game.ActionPreview
	err      error
}
type packConfirmedMsg struct {
	campaign uuid.UUID
	result   *engine.TurnResult
	err      error
}

func (a *App) updatePack(msg tea.Msg) (tea.Cmd, bool) {
	switch m := msg.(type) {
	case potionAidDiscovery:
		if m.campaign == dbutil.FromPgtype(a.campaign.ID) {
			a.turnBusy = false
			a.showPotionAid(m)
		}
		return nil, true
	case weaponAttackPreparedMsg:
		if m.campaign != dbutil.FromPgtype(a.campaign.ID) {
			return nil, true
		}
		a.turnBusy = false
		if m.err != nil || m.p == nil {
			a.systemSay("Could not preview the targeted action.")
			return nil, true
		}
		if !m.p.Available {
			a.systemSay(m.p.Reason)
			return nil, true
		}
		command, what, usage := "weapon-attack", "weapon", "/weapon-attack ITEM-ID TARGET-ID [light|nick|throw+finesse-strength|throw+finesse-dexterity|elemental-acid|elemental-cold|elemental-fire|elemental-lightning|tactical-push|tactical-sap|tactical-slow|true-strike-normal|true-strike-radiant|knock-out|reckless|brutal-EFFECT|stun]"
		if strings.HasSuffix(m.p.Intent.EntryID, ":give") {
			command, what, usage = "berry", "Goodberry recipient", "/berry-give BERRY-ID TARGET-ID"
		}
		if m.p.Intent.Kind == srd521.AllyAid {
			switch {
			case strings.HasSuffix(m.p.Intent.EntryID, purchasedKitSuffix):
				command, what, usage = "purchased-healers-kit", "helping ally", "/as ACTOR-UUID /purchased-healers-kit KIT-ID ALLY-ID"
			case strings.HasSuffix(m.p.Intent.EntryID, game.HealersKitSuffix):
				command, what, usage = "healers-kit", "helping ally", "/healers-kit KIT-ID ALLY-ID"
			case m.p.Intent.EntryID == srd521.AllyAidMedicine, m.p.Intent.EntryID == srd521.AllyAidOwnPotion:
				command, what, usage = "ally-aid", "helping ally", "/ally-aid "+m.p.Intent.EntryID+" ALLY-ID"
			default:
				command, what, usage = "ally-aid", "helping ally", "/ally-aid potion "+m.p.Intent.EntryID+" ALLY-ID"
			}
		}
		if m.p.Intent.Kind == srd521.FirstAid {
			command, what, usage = "first-aid", "first aid", "/first-aid TARGET-ID"
		}
		if m.p.Intent.Kind == srd521.ConsumableUse {
			command, what, usage = "drink", "potion", "/drink POTION-ID TARGET-ID"
		}
		if m.p.Intent.Kind == srd521.ItemUse && !strings.HasSuffix(m.p.Intent.EntryID, ":give") {
			command, usage = "item", "/item OIL-ID WEAPON-ID"
		}
		if m.p.Intent.Kind == srd521.OilDouse {
			command, what, usage = "oil-douse", "Oil", "/oil-douse OIL-ID TARGET-ID"
		}
		if m.p.Intent.Kind == combat.EncounterUnarmed {
			command, what, usage = "unarmed", "Unarmed Strike", "/unarmed TARGET-ID [OPTIONS]"
		}
		if m.p.Intent.Kind == combat.EncounterChampionCriticalMove {
			command, what, usage = "champion-critical-move", "Champion critical movement", "/champion-critical-move toward|away FEET"
		}
		if m.p.Intent.Kind == combat.EncounterStart {
			command, what, usage = "champion-initiative", "Champion Initiative", "/champion-initiative TARGET-ID"
		}
		if m.target == uuid.Nil {
			var known []string
			for _, target := range m.p.Targets {
				if target.UnavailableReason == "" {
					known = append(known, target.Label+" ("+target.ID.String()+")")
				}
			}
			if len(known) == 0 {
				a.systemSay("No known available " + what + " target.")
				return nil, true
			}
			a.systemSay("Known " + what + " targets: " + strings.Join(known, ", ") + ". Run " + usage + " to preview confirmation.")
			return nil, true
		}
		for _, target := range m.p.Targets {
			if target.ID != m.target {
				continue
			}
			if target.UnavailableReason != "" {
				a.systemSay(target.UnavailableReason)
				return nil, true
			}
			a.records.pack = &packRequest{engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: m.p.ExpectedRevision, Intent: m.p.Intent, TargetID: target.ID}, m.campaign, ""}
			a.systemSay(target.Label + ": " + strings.Join(m.p.Options, " ") + " /confirm-" + command + " or /cancel-" + command)
			return nil, true
		}
		a.systemSay("That target is unavailable.")
		return nil, true
	case fightPreparedMsg:
		if m.campaign == db.FromPgUUID(a.campaign.ID) {
			a.fightPrepared(m)
		}
		return nil, true
	case answerPreparedMsg:
		if m.campaign == db.FromPgUUID(a.campaign.ID) {
			a.answerPrepared(m)
		}
		return nil, true
	case featurePreparedMsg:
		if m.campaign == db.FromPgUUID(a.campaign.ID) {
			a.featurePrepared(m)
		}
		return nil, true
	case packPreparedMsg:
		if m.campaign != dbutil.FromPgtype(a.campaign.ID) {
			return nil, true
		}
		a.turnBusy = false
		if m.err == nil && m.p != nil {
			defer a.sceneAsked(m.p)
		}
		if m.err != nil || m.p == nil || !m.p.Available {
			if m.p != nil && (strings.HasSuffix(m.p.Intent.EntryID, game.InstantSummonsCrushSuffix) || strings.HasSuffix(m.p.Intent.EntryID, game.DrinkGreaterPotionSuffix) || m.p.Intent.Kind == srd521.AmmoStoreAction || m.p.Intent.Kind == srd521.AmmoRecoverAction || strings.HasSuffix(m.p.Intent.EntryID, game.TinderboxFireSuffix) || m.p.Intent.Kind == srd521.ItemUse && uuid.Validate(m.p.Intent.EntryID) == nil || strings.HasSuffix(m.p.Intent.EntryID, srd521.OilSquarePour) || strings.HasSuffix(m.p.Intent.EntryID, srd521.OilSquareIgnite) || srd521.IsEquipment(m.p.Intent.Kind) || srd521.IsItemActivation(m.p.Intent.Kind) && m.p.Intent.Kind != srd521.ItemUse || m.p.Intent.Kind == srd521.AdvanceLevel || m.p.Intent.Kind == combat.EncounterEndTurn || m.p.Intent.Kind == srd521.HeroicWarrior || strings.HasSuffix(m.p.Intent.EntryID, ":consult") || strings.Contains(m.p.Intent.EntryID, ":write-") || strings.HasSuffix(m.p.Intent.EntryID, ":eat") || strings.HasSuffix(m.p.Intent.EntryID, ":give") || strings.Contains(m.p.Intent.EntryID, ":lamp-")) {
				a.systemSay(m.p.Reason)
			} else {
				a.systemSay("Action unavailable. Refresh and preview again.")
			}
			return nil, true
		}
		a.records.pack = &packRequest{engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: m.p.ExpectedRevision, Intent: m.p.Intent}, m.campaign, ""}
		cmd := a.records.pack.command()
		a.systemSay(strings.Join(m.p.Options, " ") + " /confirm-" + cmd + " or /cancel-" + cmd)
	case packConfirmedMsg:
		if m.campaign != dbutil.FromPgtype(a.campaign.ID) {
			return nil, true
		}
		a.turnBusy = false
		switch {
		case errors.Is(m.err, engine.ErrActionRefresh):
			a.records.pack = nil
			a.systemSay("Action state changed. Preview again.")
		case m.err != nil || m.result == nil:
			if p := a.records.pack; p != nil {
				a.systemSay("Delivery uncertain. Retry with /confirm-" + p.command())
			}
		default:
			a.records.pack = nil
			a.systemSay(m.result.Narrative)
		}
	case narrative.SubmitMsg:
		f := strings.Fields(strings.ToLower(m.Input))
		if len(f) == 0 {
			return nil, false
		}
		switch f[0] {
		case "/fight", "/confirm-fight", "/cancel-fight", "/feature", "/confirm-feature", "/cancel-feature", "/gear", "/confirm-gear", "/cancel-gear", "/answer", "/confirm-answer", "/cancel-answer", "/pact-blade", "/confirm-pact-blade", "/cancel-pact-blade", "/ally-aid", "/confirm-ally-aid", "/cancel-ally-aid", "/first-aid", "/confirm-first-aid", "/cancel-first-aid", "/purchased-healers-kit", "/confirm-purchased-healers-kit", "/cancel-purchased-healers-kit", "/drink-greater-potion", "/confirm-drink-greater-potion", "/cancel-drink-greater-potion", "/healers-kit", "/confirm-healers-kit", "/cancel-healers-kit", "/ammo-store", "/recover-ammo", "/confirm-ammo", "/cancel-ammo", "/tinderbox-fire", "/confirm-tinderbox-fire", "/cancel-tinderbox-fire", "/oil-douse", "/confirm-oil-douse", "/cancel-oil-douse", "/berry-eat", "/berry-give", "/confirm-berry", "/cancel-berry", "/crush-summons", "/confirm-crush-summons", "/cancel-crush-summons", "/oil-space", "/confirm-oil-space", "/cancel-oil-space", "/lamp", "/confirm-lamp", "/cancel-lamp", "/don", "/doff", "/hold", "/stow", "/confirm-equipment", "/cancel-equipment", "/attune", "/unattune", "/confirm-attune", "/cancel-attune", "/drink", "/confirm-drink", "/cancel-drink", "/consult", "/confirm-consult", "/cancel-consult", "/write-pages", "/confirm-write-pages", "/cancel-write-pages", "/unpack", "/confirm-unpack", "/cancel-unpack", "/item", "/confirm-item", "/cancel-item", "/utilize", "/confirm-utilize", "/cancel-utilize", "/advance", "/confirm-advance", "/cancel-advance", "/weapon-attack", "/confirm-weapon-attack", "/cancel-weapon-attack", "/champion-initiative", "/confirm-champion-initiative", "/cancel-champion-initiative", "/unarmed", "/confirm-unarmed", "/cancel-unarmed", "/champion-unarmed", "/champion-critical-move", "/confirm-champion-critical-move", "/cancel-champion-critical-move", "/champion-end-turn", "/confirm-champion-end-turn", "/cancel-champion-end-turn", "/heroic-warrior", "/confirm-heroic-warrior", "/cancel-heroic-warrior":
		default:
			return nil, false
		}
		se, ok := a.engine.(packEngine)
		if !ok || a.turnBusy {
			return nil, true
		}
		ctx, campaign := a.ctx, dbutil.FromPgtype(a.campaign.ID)
		if p := a.records.pack; p != nil && p.campaign == campaign {
			cmd := p.command()
			if f[0] == "/cancel-"+cmd && len(f) == 1 {
				a.records.pack = nil
				a.systemSay("Action prompt dismissed.")
				return nil, true
			}
			if f[0] == "/confirm-"+cmd && len(f) == 1 {
				a.turnBusy = true
				return func() tea.Msg {
					r, err := se.ConfirmAction(ctx, campaign, p.PreparedAction)
					return packConfirmedMsg{campaign, r, err}
				}, true
			}
			a.systemSay("Use /confirm-" + cmd + " or /cancel-" + cmd + ".")
			return nil, true
		}
		if f[0] == "/fight" {
			return a.previewFight(ctx, campaign, f), true
		}
		if f[0] == "/feature" || f[0] == "/gear" {
			return a.previewListed(ctx, campaign, f), true
		}
		if f[0] == "/answer" {
			return a.previewAnswer(ctx, campaign, f[1:]), true
		}
		if f[0] == "/pact-blade" {
			return a.previewPactBlade(ctx, campaign, strings.Fields(m.Input)), true
		}
		if f[0] == "/crush-summons" {
			reader, ok := a.engine.(interface {
				PreviewHeldSummons(context.Context, uuid.UUID, uuid.UUID) (*game.ActionPreview, error)
			})
			if ok && len(f) == 2 {
				if id, err := uuid.Parse(f[1]); err == nil {
					a.turnBusy = true
					return func() tea.Msg {
						p, err := reader.PreviewHeldSummons(ctx, campaign, id)
						return packPreparedMsg{campaign, p, err}
					}, true
				}
			}
			a.systemSay("Use /crush-summons SAPPHIRE-ID.")
			return nil, true
		}

		if len(f) == 2 && f[0] == "/ally-aid" && f[1] == "potion" {
			reader, ok := a.engine.(potionAidEngine)
			owner := a.records.gm.owner
			if !ok || owner == uuid.Nil || owner != dbutil.FromPgtype(a.campaign.CreatedBy) {
				a.showPotionAid(potionAidDiscovery{})
				return nil, true
			}
			a.turnBusy = true
			return func() tea.Msg { return inspectPotionAid(ctx, reader, campaign, owner) }, true
		}

		if f[0] == "/ally-aid" {
			reader, supported := a.engine.(interface {
				PreviewAllyAid(context.Context, uuid.UUID, string) (*game.ActionPreview, error)
			})
			entry, target, valid := parseAllyAid(f[1:])
			if !valid {
				a.systemSay(allyAidUsage)
				return nil, true
			}
			if !supported {
				a.systemSay("Ally aid is unavailable for this campaign.")
				return nil, true
			}
			a.turnBusy = true
			return func() tea.Msg {
				p, err := reader.PreviewAllyAid(ctx, campaign, entry)
				return weaponAttackPreparedMsg{packPreparedMsg{campaign, p, err}, target}
			}, true
		}
		if f[0] == "/first-aid" {
			reader, supported := a.engine.(interface {
				PreviewFirstAid(context.Context, uuid.UUID) (*game.ActionPreview, error)
			})
			target := uuid.Nil
			var err error
			if len(f) == 2 {
				target, err = uuid.Parse(f[1])
			}
			if !supported || len(f) > 2 || err != nil || len(f) == 2 && target == uuid.Nil {
				a.systemSay("Use /first-aid [TARGET-ID] to help a creature that was knocked out. Omit the target ID to list them.")
				return nil, true
			}
			a.turnBusy = true
			return func() tea.Msg {
				p, err := reader.PreviewFirstAid(ctx, campaign)
				return weaponAttackPreparedMsg{packPreparedMsg{campaign, p, err}, target}
			}, true
		}
		if f[0] == "/purchased-healers-kit" {
			actor, named := engine.ActorFromContext(ctx)
			if !named || actor == uuid.Nil || len(f) != 3 {
				a.systemSay("Use /as ACTOR-UUID /purchased-healers-kit KIT-ID ALLY-ID.")
				return nil, true
			}
			kit, kitErr := uuid.Parse(f[1])
			target, targetErr := uuid.Parse(f[2])
			if kitErr != nil || targetErr != nil || kit == uuid.Nil || target == uuid.Nil {
				a.systemSay("Use /as ACTOR-UUID /purchased-healers-kit KIT-ID ALLY-ID.")
				return nil, true
			}
			reader, ok := a.engine.(interface {
				PreviewPurchasedHealersKitAid(context.Context, uuid.UUID, uuid.UUID) (*game.ActionPreview, error)
			})
			if !ok {
				a.systemSay("Purchased Kit aid is unavailable.")
				return nil, true
			}
			a.turnBusy = true
			return func() tea.Msg {
				p, err := reader.PreviewPurchasedHealersKitAid(ctx, campaign, kit)
				if p != nil && (p.Intent.ActorID != actor || p.Intent.Kind != srd521.AllyAid || p.Intent.EntryID != kit.String()+purchasedKitSuffix) {
					return weaponAttackPreparedMsg{packPreparedMsg{campaign, nil, engine.ErrActionRefresh}, target}
				}
				return weaponAttackPreparedMsg{packPreparedMsg{campaign, p, err}, target}
			}, true
		}
		if f[0] == "/healers-kit" {
			reader, supported := a.engine.(interface {
				PreviewHealersKitAid(context.Context, uuid.UUID, uuid.UUID) (*game.ActionPreview, error)
			})
			if supported && (len(f) == 2 || len(f) == 3) {
				kit, err := uuid.Parse(f[1])
				target := uuid.Nil
				if err == nil && len(f) == 3 {
					target, err = uuid.Parse(f[2])
				}
				if err == nil && kit != uuid.Nil {
					a.turnBusy = true
					return func() tea.Msg {
						p, err := reader.PreviewHealersKitAid(ctx, campaign, kit)
						return weaponAttackPreparedMsg{packPreparedMsg{campaign, p, err}, target}
					}, true
				}
			}
			a.systemSay("Use /healers-kit KIT-ID [ALLY-ID]. Omit ally to list known helping allies.")
			return nil, true
		}
		if f[0] == "/tinderbox-fire" {
			reader, supported := a.engine.(interface {
				PreviewTinderboxFire(context.Context, uuid.UUID, uuid.UUID) (*game.ActionPreview, error)
			})
			if supported && len(f) == 2 {
				if id, err := uuid.Parse(f[1]); err == nil {
					a.turnBusy = true
					return func() tea.Msg {
						p, err := reader.PreviewTinderboxFire(ctx, campaign, id)
						return packPreparedMsg{campaign, p, err}
					}, true
				}
			}
			a.systemSay("Use /tinderbox-fire TINDERBOX-ID.")
			return nil, true
		}
		if f[0] == "/oil-space" {
			reader, ok := a.engine.(interface {
				PreviewOilSquare(context.Context, uuid.UUID, uuid.UUID, bool) (*game.ActionPreview, error)
			})
			if ok && len(f) == 3 && (f[2] == "pour" || f[2] == "ignite") {
				if id, err := uuid.Parse(f[1]); err == nil && id != uuid.Nil {
					a.turnBusy = true
					return func() tea.Msg {
						p, err := reader.PreviewOilSquare(ctx, campaign, id, f[2] == "ignite")
						return packPreparedMsg{campaign, p, err}
					}, true
				}
			}
			a.systemSay("Use /oil-space ITEM-ID pour|ignite.")
			return nil, true
		}
		if f[0] == "/lamp" {
			reader, supported := a.engine.(interface {
				PreviewLamp(context.Context, uuid.UUID, uuid.UUID, bool) (*game.ActionPreview, error)
			})
			if supported && len(f) == 3 && (f[2] == "ignite" || f[2] == "extinguish") {
				if id, err := uuid.Parse(f[1]); err == nil {
					a.turnBusy = true
					return func() tea.Msg {
						p, err := reader.PreviewLamp(ctx, campaign, id, f[2] == "ignite")
						return packPreparedMsg{campaign, p, err}
					}, true
				}
			}
			if len(f) == 3 && (f[2] == "lower" || f[2] == "raise") {
				reader, ok := a.engine.(interface {
					PreviewLanternHood(context.Context, uuid.UUID, uuid.UUID, bool) (*game.ActionPreview, error)
				})
				if id, err := uuid.Parse(f[1]); ok && err == nil {
					a.turnBusy = true
					return func() tea.Msg {
						p, err := reader.PreviewLanternHood(ctx, campaign, id, f[2] == "lower")
						return packPreparedMsg{campaign, p, err}
					}, true
				}
			}

			a.systemSay("Use /lamp ITEM-ID ignite|extinguish (Lamp, Lantern, Candle or Torch), or /lamp HOODED-LANTERN-ID lower|raise.")
			return nil, true
		}
		if f[0] == "/berry-eat" || f[0] == "/berry-give" {
			reader, ok := a.engine.(interface {
				PreviewGoodberry(context.Context, uuid.UUID, uuid.UUID, bool) (*game.ActionPreview, error)
			})
			give := f[0] == "/berry-give"
			actor, named := engine.ActorFromContext(ctx)
			if named && !give {
				raw := strings.Fields(m.Input)
				if len(raw) != 2 {
					a.systemSay("Use /as ACTOR-UUID /berry-eat BERRY-ID.")
					return nil, true
				}
				id, err := uuid.Parse(raw[1])
				if err != nil || id == uuid.Nil || id.String() != raw[1] || actor == uuid.Nil {
					a.systemSay("Use /as ACTOR-UUID /berry-eat BERRY-ID.")
					return nil, true
				}
			}

			if ok && (len(f) == 2 || give && len(f) == 3) {
				id, err := uuid.Parse(f[1])
				target := uuid.Nil
				if err == nil && len(f) == 3 {
					target, err = uuid.Parse(f[2])
				}
				if err == nil {
					a.turnBusy = true
					return func() tea.Msg {
						p, err := reader.PreviewGoodberry(ctx, campaign, id, give)
						if named && !give && p != nil && (p.Intent.ActorID != actor || p.Intent.Kind != srd521.ItemUse ||
							p.Intent.EntryID != id.String()+":eat" || len(p.Targets) != 0) {
							return packPreparedMsg{campaign, nil, engine.ErrActionRefresh}
						}

						if give {
							return weaponAttackPreparedMsg{packPreparedMsg{campaign, p, err}, target}
						}
						return packPreparedMsg{campaign, p, err}
					}, true
				}
			}
			a.systemSay("Use /berry-eat BERRY-ID or /berry-give BERRY-ID [TARGET-ID].")
			return nil, true
		}
		if f[0] == "/oil-douse" {
			reader, ok := a.engine.(interface {
				PreviewOilDouse(context.Context, uuid.UUID, uuid.UUID) (*game.ActionPreview, error)
			})
			if ok && (len(f) == 2 || len(f) == 3) {
				id, err := uuid.Parse(f[1])
				var target uuid.UUID
				if len(f) == 3 && err == nil {
					target, err = uuid.Parse(f[2])
					if target == uuid.Nil {
						err = errors.New("missing target")
					}
				}
				if err == nil && id != uuid.Nil {
					a.turnBusy = true
					return func() tea.Msg {
						p, err := reader.PreviewOilDouse(ctx, campaign, id)
						return weaponAttackPreparedMsg{packPreparedMsg{campaign, p, err}, target}
					}, true
				}
			}
			a.systemSay("Use /oil-douse OIL-ID [KNOWN-TARGET-ID]. Omit target to list eligible creatures and agreed objects.")
			return nil, true
		}
		if f[0] == "/ammo-store" || f[0] == "/recover-ammo" {
			reader, supported := a.engine.(interface {
				PreviewAmmoAction(context.Context, uuid.UUID, string, bool) (*game.ActionPreview, error)
			})
			recover := f[0] == "/recover-ammo"
			entry := ""
			valid := recover && len(f) == 1
			if !recover && len(f) == 3 {
				_, err := uuid.Parse(f[1])
				_, storeErr := uuid.Parse(f[2])
				valid = err == nil && (storeErr == nil || f[2] == "remove")
				entry = f[1] + ":" + f[2]
			}
			if supported && valid {
				a.turnBusy = true
				return func() tea.Msg {
					p, err := reader.PreviewAmmoAction(ctx, campaign, entry, recover)
					return packPreparedMsg{campaign, p, err}
				}, true
			}
			a.systemSay("Use /ammo-store AMMO-ID STORE-ID or /ammo-store AMMO-ID remove; /recover-ammo searches the last battlefield.")
			return nil, true
		}
		if f[0] == "/don" || f[0] == "/doff" || f[0] == "/hold" || f[0] == "/stow" {
			reader, supported := a.engine.(interface {
				PreviewArmor(context.Context, uuid.UUID, uuid.UUID, bool) (*game.ActionPreview, error)
			})
			if supported && len(f) == 2 {
				if id, err := uuid.Parse(f[1]); err == nil {
					a.turnBusy = true
					return func() tea.Msg {
						p, err := reader.PreviewArmor(ctx, campaign, id, f[0] == "/doff" || f[0] == "/stow")
						return packPreparedMsg{campaign, p, err}
					}, true
				}
			}
			a.systemSay("Use /don or /doff ITEM-ID for armor, Shields and worn magic items, and /hold or /stow ITEM-ID for weapons, wands and Spellcasting Foci. The inventory lists the IDs.")
			return nil, true
		}
		if f[0] == "/attune" || f[0] == "/unattune" {
			reader, supported := a.engine.(interface {
				PreviewAttune(context.Context, uuid.UUID, uuid.UUID, bool) (*game.ActionPreview, error)
			})
			if supported && len(f) == 2 {
				if id, err := uuid.Parse(f[1]); err == nil {
					a.turnBusy = true
					return func() tea.Msg {
						p, err := reader.PreviewAttune(ctx, campaign, id, f[0] == "/unattune")
						return packPreparedMsg{campaign, p, err}
					}, true
				}
			}
			a.systemSay("Use /attune or /unattune ITEM-ID. It takes a Short Rest. The inventory lists the IDs.")
			return nil, true
		}
		if f[0] == "/drink" {
			reader, supported := a.engine.(interface {
				PreviewPotion(context.Context, uuid.UUID, uuid.UUID) (*game.ActionPreview, error)
			})
			if supported && (len(f) == 2 || len(f) == 3) {
				id, err := uuid.Parse(f[1])
				var target uuid.UUID
				if err == nil && len(f) == 3 {
					target, err = uuid.Parse(f[2])
				}
				if err == nil {
					a.turnBusy = true
					return func() tea.Msg {
						p, err := reader.PreviewPotion(ctx, campaign, id)
						if p != nil && len(f) == 2 {
							target = p.Intent.ActorID
						}
						return weaponAttackPreparedMsg{packPreparedMsg{campaign, p, err}, target}
					}, true
				}
			}
			a.systemSay("Use /drink POTION-ID, or /drink POTION-ID TARGET-ID to give it to someone else.")
			return nil, true
		}
		if f[0] == "/consult" {
			reader, supported := a.engine.(interface {
				PreviewConsult(context.Context, uuid.UUID, uuid.UUID) (*game.ActionPreview, error)
			})
			if supported && len(f) == 2 {
				if id, err := uuid.Parse(f[1]); err == nil {
					a.turnBusy = true
					return func() tea.Msg {
						p, err := reader.PreviewConsult(ctx, campaign, id)
						return packPreparedMsg{campaign, p, err}
					}, true
				}
			}
			a.systemSay("Use /consult BOOK-ID from inventory.")
			return nil, true
		}
		if f[0] == "/write-pages" {
			writer, supported := a.engine.(interface {
				PreviewWriting(context.Context, uuid.UUID, uuid.UUID, int) (*game.ActionPreview, error)
			})
			if supported && len(f) == 3 && (f[2] == "1" || f[2] == "10") {
				if id, err := uuid.Parse(f[1]); err == nil {
					pages, _ := strconv.Atoi(f[2])
					a.turnBusy = true
					return func() tea.Msg {
						p, err := writer.PreviewWriting(ctx, campaign, id, pages)
						return packPreparedMsg{campaign, p, err}
					}, true
				}
			}
			a.systemSay("Use /write-pages PARCHMENT-ID 1 or /write-pages PARCHMENT-ID 10.")
			return nil, true
		}
		if f[0] == "/heroic-warrior" {
			reader, supported := a.engine.(interface {
				PreviewHeroicWarrior(context.Context, uuid.UUID, string) (*game.ActionPreview, error)
			})
			if supported && len(f) == 2 && (f[1] == srd521.HeroicWarriorGain || f[1] == srd521.HeroicWarriorDecline) {
				a.turnBusy = true
				return func() tea.Msg {
					p, err := reader.PreviewHeroicWarrior(ctx, campaign, f[1])
					return packPreparedMsg{campaign, p, err}
				}, true
			}
			a.systemSay("Use /heroic-warrior gain or /heroic-warrior decline immediately at the start of your Champion turn.")
			return nil, true
		}
		if f[0] == "/champion-end-turn" {
			reader, supported := a.engine.(interface {
				PreviewChampionEndTurn(context.Context, uuid.UUID) (*game.ActionPreview, error)
			})
			if supported && len(f) == 1 {
				a.turnBusy = true
				return func() tea.Msg {
					p, err := reader.PreviewChampionEndTurn(ctx, campaign)
					return packPreparedMsg{campaign, p, err}
				}, true
			}
			a.systemSay("Use /champion-end-turn on your own Champion turn.")
			return nil, true
		}
		if f[0] == "/champion-critical-move" {
			reader, supported := a.engine.(interface {
				PreviewChampionCriticalMove(context.Context, uuid.UUID, string) (*game.ActionPreview, error)
			})
			if len(f) == 2 && f[1] == "decline" && supported {
				a.turnBusy = true
				return func() tea.Msg {
					p, err := reader.PreviewChampionCriticalMove(ctx, campaign, "")
					return packPreparedMsg{campaign, p, err}
				}, true
			}
			if len(f) == 3 {
				feet, err := strconv.Atoi(f[2])
				entry := srd521.ChampionCriticalMoveEntry(f[1], feet)
				if supported && err == nil {
					a.turnBusy = true
					return func() tea.Msg {
						p, err := reader.PreviewChampionCriticalMove(ctx, campaign, entry)
						return packPreparedMsg{campaign, p, err}
					}, true
				}
			}
			a.systemSay("Use /champion-critical-move decline or /champion-critical-move toward|away FEET immediately after a Champion’s Critical Hit.")
			return nil, true
		}
		if f[0] == "/champion-unarmed" {
			f[0] = "/unarmed"
		}
		if f[0] == "/champion-initiative" || f[0] == "/unarmed" {
			reader, supported := a.engine.(interface {
				PreviewChampionInitiative(context.Context, uuid.UUID) (*game.ActionPreview, error)
			})
			var prepare func(context.Context, uuid.UUID) (*game.ActionPreview, error)
			usage := "Use " + f[0] + " [KNOWN-TARGET-ID] to list or select a target."
			if f[0] == "/unarmed" {
				usage += " " + unarmedUsage
				entry := srd521.UnarmedDamage
				if options, ok := srd521.UnarmedEntry(f[len(f)-1]); ok && len(f) > 1 {
					entry, f = options, f[:len(f)-1]
				}
				other, ok := a.engine.(interface {
					PreviewUnarmed(context.Context, uuid.UUID, string) (*game.ActionPreview, error)
				})
				supported = ok
				if ok {
					prepare = func(ctx context.Context, campaign uuid.UUID) (*game.ActionPreview, error) {
						return other.PreviewUnarmed(ctx, campaign, entry)
					}
				}
			} else if supported {
				prepare = reader.PreviewChampionInitiative
			}
			var target uuid.UUID
			var err error
			if len(f) == 2 {
				target, err = uuid.Parse(f[1])
			}
			if !supported || len(f) > 2 || err != nil || (len(f) == 2 && target == uuid.Nil) {
				a.systemSay(usage)
				return nil, true
			}
			a.turnBusy = true
			return func() tea.Msg {
				p, err := prepare(ctx, campaign)
				return weaponAttackPreparedMsg{packPreparedMsg{campaign, p, err}, target}
			}, true
		}
		if f[0] == "/weapon-attack" {
			if attack, supported := a.engine.(weaponAttackEngine); supported && len(f) >= 2 && len(f) <= 4 {
				item, itemErr := uuid.Parse(f[1])
				var target uuid.UUID
				var targetErr error
				mode := ""
				if len(f) == 3 && validTerminalWeaponMode(f[2]) {
					mode = f[2]
				} else if len(f) >= 3 {
					target, targetErr = uuid.Parse(f[2])
					if target == uuid.Nil {
						targetErr = errors.New("missing target")
					}
				}
				if len(f) == 4 {
					mode = f[3]
				}
				if itemErr == nil && targetErr == nil && item != uuid.Nil && (mode == "" || validTerminalWeaponMode(mode)) {
					a.turnBusy = true
					return func() tea.Msg {
						p, err := attack.PreviewWeaponAttack(ctx, campaign, item, mode)
						return weaponAttackPreparedMsg{packPreparedMsg{campaign, p, err}, target}
					}, true
				}
			}
			a.systemSay("Use /weapon-attack WEAPON-ID [KNOWN-TARGET-ID] [two-hands|throw|light|nick|speed|elemental-fire|elemental-cold|elemental-acid|elemental-lightning|tactical-push|tactical-sap|tactical-slow|true-strike-normal|true-strike-radiant|no-mastery|knock-out]. Join choices with +. " +
				"Your features and spells add more: cunning-poison, cunning-trip, cunning-withdraw, cunning-daze, cunning-knock-out, cunning-obscure or cunning-stealth-attack; divine-radiant or divine-necrotic; primal-cold, -fire, -lightning or -thunder; sacred-radiant; pact-necrotic, -psychic or -radiant; eldritch-smite[-prone]; lifedrinker[-heal]; hurl-through-hell[-slot]; shillelagh-force; and cleave-, horde- or superior- followed by another creature's ID. " +
				" Add +scroll:SCROLL-ID to cast True Strike from a Spell Scroll. On your turn an attack draws a weapon you aren't holding. Omit the target ID to list eligible targets.")
			return nil, true
		}
		if f[0] == "/advance" {
			advance, supported := a.engine.(advancementEngine)
			entry := strings.Join(f[1:], "+")
			if len(f) >= 2 && f[1] != "fixed" && f[1] != "roll" {
				entry = f[1] + ":" + strings.Join(f[2:], "+")
			}
			if supported && len(f) >= 2 && len(f) <= 40 {
				a.turnBusy = true
				return func() tea.Msg {
					p, err := advance.PreviewAdvancement(ctx, campaign, entry)
					return packPreparedMsg{campaign, p, err}
				}, true
			}
			a.systemSay("Use /advance fixed or /advance roll, followed by each choice this level asks for, separated by spaces. Your character sheet lists the choices and their names once you have the XP. Repeat a verb for each new spell, such as learn-spell/bless learn-spell/command. Put skills, Metamagic options and replacements in one choice, such as expertise/arcana/history or swap-cantrip/OLD/NEW. Fighters first add keep or a new Fighting Style: archery, defense, great-weapon-fighting or two-weapon-fighting. They then add champion for level 3, a new mastery weapon for levels 4, 10 and 16 (light_crossbow), or a second style for level 7. Choose feats after advancing with /choices. To take the level in another class, name it first: /advance wizard lists what that class asks for, and /advance wizard fixed, followed by those choices, takes it. A character with several classes always names one.")
			return nil, true
		}
		if f[0] == "/utilize" && len(f) == 3 {
			id, err := uuid.Parse(f[1])
			index, e := strconv.Atoi(f[2])
			tools, ok := a.engine.(toolEngine)
			if ok && err == nil && e == nil && index > 0 && strconv.Itoa(index) == f[2] {
				a.turnBusy = true
				return func() tea.Msg {
					p, err := tools.PreviewTool(ctx, campaign, id, index)
					return packPreparedMsg{campaign, p, err}
				}, true
			}
		}
		if f[0] == "/unpack" && len(f) == 2 {
			if id, err := uuid.Parse(f[1]); err == nil {
				a.turnBusy = true
				return func() tea.Msg { p, err := se.PreviewPack(ctx, campaign, id); return packPreparedMsg{campaign, p, err} }, true
			}
		}
		if f[0] == "/drink-greater-potion" {
			actor, named := engine.ActorFromContext(ctx)
			raw := strings.Fields(m.Input)
			if !named || actor == uuid.Nil || len(raw) != 2 {
				a.systemSay("Use /as ACTOR-UUID /drink-greater-potion ITEM-ID.")
				return nil, true
			}
			id, err := uuid.Parse(raw[1])
			if err != nil || id == uuid.Nil || id.String() != raw[1] {
				a.systemSay("Use /as ACTOR-UUID /drink-greater-potion ITEM-ID.")
				return nil, true
			}
			service, ok := a.engine.(interface {
				PreviewDrinkGreaterPotion(context.Context, uuid.UUID, uuid.UUID) (*game.ActionPreview, error)
			})
			if !ok {
				a.systemSay("Greater Potion use is unavailable.")
				return nil, true
			}
			a.turnBusy = true
			return func() tea.Msg {
				p, err := service.PreviewDrinkGreaterPotion(ctx, campaign, id)
				if p != nil && (p.Intent.ActorID != actor || p.Intent.Kind != srd521.ItemUse ||
					p.Intent.EntryID != id.String()+game.DrinkGreaterPotionSuffix || len(p.Targets) != 0) {
					return packPreparedMsg{campaign, nil, engine.ErrActionRefresh}
				}
				return packPreparedMsg{campaign, p, err}
			}, true
		}
		if f[0] == "/item" && (len(f) == 2 || len(f) == 3) {
			if service, ok := a.engine.(interface {
				PreviewItemUse(context.Context, uuid.UUID, uuid.UUID) (*game.ActionPreview, error)
			}); ok {
				id, err := uuid.Parse(f[1])
				target := uuid.Nil
				if err == nil && len(f) == 3 {
					target, err = uuid.Parse(f[2])
				}
				if err == nil {
					a.turnBusy = true
					return func() tea.Msg {
						p, err := service.PreviewItemUse(ctx, campaign, id)
						// An Oil of Sharpness coats one of the weapons its preview offers.
						if err == nil && p != nil && slices.Contains(p.SourceIDs, srd521.OilOfSharpnessSource) {
							return weaponAttackPreparedMsg{packPreparedMsg{campaign, p, nil}, target}
						}
						return packPreparedMsg{campaign, p, err}
					}, true
				}
			}
		}
		a.systemSay("Use /item ITEM-ID, /item OIL-ID WEAPON-ID, /unpack ITEM-ID or /utilize ITEM-ID TASK-NUMBER from inventory.")
	default:
		return nil, false
	}
	return nil, true
}

// unarmedUsage lists the options /unarmed takes.
const unarmedUsage = "Options follow the target, joined with +: damage (or martial-arts, damage-force, martial-arts-force, damage-reckless), grapple, shove-push or shove-prone; then dex, bonus, flurry (with hand-addle, hand-push or hand-topple for each strike), stun, palm, grab, brutal-EFFECT, follow-FEET or knock-out. For example: martial-arts+dex+bonus."

func validTerminalWeaponMode(mode string) bool {
	mode, _, ok := engine.SplitScrollMode(mode)
	if ok {
		_, _, ok = srd521.ParseWeaponEntry("item+" + mode)
	}
	return ok
}
