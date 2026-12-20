package tui

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const allyAidUsage = "Use /ally-aid medicine [ALLY-ID] or /ally-aid potion POTION-ID [ALLY-ID]. Omit ally to list known helping allies."

func parseAllyAid(args []string) (entry string, target uuid.UUID, valid bool) {
	if len(args) == 0 {
		return "", uuid.Nil, false
	}
	switch args[0] {
	case srd521.AllyAidMedicine:
		entry, args = srd521.AllyAidMedicine, args[1:]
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
