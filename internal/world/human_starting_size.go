package world

import (
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

var ErrStartingHumanSize = errors.New("choose Small or Medium only for a supported SRD 5.2.1 Human Acolyte Cleric")

type humanStartingSize string

// startingHumanSize qualifies only an explicit choice on the already validated build.
func startingHumanSize(selected *string, build *srd521.SupportedBuild) (humanStartingSize, error) {
	if selected == nil {
		return "", nil
	}
	if build == nil || build.Pending() || build.Origin != "Human" || build.Class != "Cleric" || build.Background != "Acolyte" {
		return "", ErrStartingHumanSize
	}
	switch *selected {
	case "small", "medium":
		return humanStartingSize(*selected), nil
	default:
		return "", ErrStartingHumanSize
	}
}
