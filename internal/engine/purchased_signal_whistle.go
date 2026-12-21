package engine

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func confirmPurchasedSignal(pc domain.PlayerCharacter, prepared *game.StoredAction) (*srd521.ItemReceipt, error) {
	if !prepared.Item.Encounter {
		return nil, ErrActionRefresh
	}
	return &srd521.ItemReceipt{
		RulesVersion: "srd-5.2.1", Kind: srd521.ItemUse, Item: "Signal Whistle", Action: srd521.ActionUtilize,
		TimeBefore: prepared.Clock, TimeAfter: prepared.Clock,
		SourceIDs: []string{game.PurchasedSignalIdentity, "srd-5.2.1:content/rules-glossary/utilize"},
		Reason:    fmt.Sprintf("%s blows a Signal Whistle; its sound can carry up to %d feet.", pc.Name, srd521.SignalWhistleFeet),
	}, nil
}
