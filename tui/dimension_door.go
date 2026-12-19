package tui

import (
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func doorNumber(arg string, count int) (int, bool) {
	n, err := strconv.Atoi(arg)
	return n - 1, err == nil && n >= 1 && n <= count
}

func doorVector(arg string) *srd521.DoorVector {
	parts := strings.Split(arg, ",")
	if len(parts) != 3 {
		return nil
	}
	var xs srd521.DoorVector
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil
		}
		xs[i] = n
	}
	return &xs
}
