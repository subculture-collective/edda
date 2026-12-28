package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// grantYields puts what a patch of a Robe of Useful Items becomes into its wearer's hands:
// things and coins into the inventory, animals and a boat among its transports. It returns
// what the wearer has now, or "".
func grantYields(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, plan *game.CohortPlan, now int) (string, error) {
	return gain(ctx, tx, campaign, actor, srd521.PowerYields(plan.Spell.ID), plan.Scribed, now)
}

// gain puts the things into the character's hands and says which. scribed is the scroll among
// them, or nil.
func gain(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, yields []srd521.Yield, scribed *srd521.MagicGift, now int) (string, error) {
	var got []string
	for _, y := range yields {
		var text string
		var err error
		switch {
		case y.GP > 0:
			text = fmt.Sprintf("%d GP", y.GP)
			err = gainGold(ctx, tx, campaign, actor, y.GP)
		case y.Animal != "":
			text, err = gainTransport(ctx, tx, campaign, actor, srd521.TransportAnimal, y.Animal, y.Name, y.Count)
		case y.Vessel != "":
			text, err = gainTransport(ctx, tx, campaign, actor, srd521.TransportVessel, y.Vessel, y.Name, y.Count)
		case y.Scroll:
			if scribed == nil {
				return "", ErrActionRefresh
			}
			item := scribed.Item
			text = "a " + item.Name
			err = gainItem(ctx, tx, campaign, actor, item.Name, item.Listing.ItemType(), item.Listing.Rarity, "", 1, scribed.Properties)
		case y.Prize != "":
			text = fmt.Sprintf("%d x %s", y.Count, y.Prize)
			err = gainItem(ctx, tx, campaign, actor, y.Prize, string(domain.ItemTypeQuest), "common", y.About, y.Count, map[string]any{game.StoryItemKey: true})
		default:
			name, kind, properties, wrong := y.Item(now)
			if wrong != nil {
				return "", wrong
			}
			text = fmt.Sprintf("%d x %s", y.Count, name)
			switch {
			case y.Lit && y.Gear == srd521.Torch:
				text += ", lit"
			case y.Lit:
				text += ", full of oil and lit"
			}
			err = gainItem(ctx, tx, campaign, actor, name, kind, "common", "", y.Count, properties)
		}
		if err != nil {
			return "", err
		}
		got = append(got, text)
	}
	if len(got) == 0 {
		return "", nil
	}
	return " You have " + strings.Join(got, " and ") + " now.", nil
}

func gainItem(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, name, kind, rarity, about string, quantity int, properties map[string]any) error {
	encoded, err := json.Marshal(properties)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, `INSERT INTO items(campaign_id,player_character_id,name,description,item_type,rarity,equipped,quantity,properties) VALUES($1,$2,$3,NULLIF($4,''),$5,$6,false,$7,$8)`,
		db.ToPgUUID(campaign), actor, name, about, kind, rarity, quantity, encoded)
}

// gainGold adds coins to the character's purse. Without one purse that can be read the coins
// stay in the bag they came in.
func gainGold(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, gold int64) error {
	holding, _, err := game.ReadCoinHolding(ctx, tx, campaign, actor, true)
	if err != nil {
		return err
	}
	if holding == nil {
		return gainItem(ctx, tx, campaign, actor, fmt.Sprintf("Bag of %d GP", gold), string(domain.ItemTypeQuest), "common", fmt.Sprintf("A bag with %d Gold Pieces.", gold), 1, map[string]any{game.StoryItemKey: true})
	}
	after, err := holding.Coins.Credit(srd521.Coins{GP: gold})
	if err != nil {
		return ErrActionRefresh
	}
	written, err := game.WriteCoinHolding(ctx, tx, campaign, actor, holding, after)
	if err == nil && !written {
		err = ErrActionRefresh
	}
	return err
}

// gainTransport records animals or a vessel as the character's own, each under a name that
// nothing else in the campaign has.
func gainTransport(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, kind, row, label string, count int) (string, error) {
	identity, _, err := srd521.TransportRow(kind, row)
	if err != nil {
		return "", err
	}
	var state game.TransportState
	if vessel, ok := srd521.VesselRowNamed(identity); kind == srd521.TransportVessel && ok {
		state.HitPoints = &vessel.HitPoints
	}
	encoded, err := json.Marshal(state)
	if err != nil {
		return "", err
	}
	var names []string
	for n := 1; len(names) < count; n++ {
		name := label
		if n > 1 {
			name = fmt.Sprintf("%s %d", label, n)
		}
		tag, err := tx.Exec(ctx, `INSERT INTO srd521_transports(campaign_id,character_id,kind,identity,row_id,state) SELECT $1,$2,$3,$4,$5,$6
 WHERE NOT EXISTS(SELECT 1 FROM srd521_transports WHERE campaign_id=$1 AND lower(identity)=lower($4::text) AND status='open')`, db.ToPgUUID(campaign), actor, kind, name, identity, encoded)
		if err != nil {
			return "", err
		}
		if tag.RowsAffected() == 1 {
			names = append(names, name)
		}
	}
	return strings.Join(names, " and "), nil
}
