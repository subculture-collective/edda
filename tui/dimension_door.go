package tui

import (
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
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

func doorArrival(arg string) (*bool, *srd521.DoorObjectFill, bool) {
	yes := true
	if arg == "free" {
		return &yes, nil, true
	}
	parts := strings.Split(arg, ":")
	if len(parts) < 2 || parts[0] != "resolve" {
		return nil, nil, false
	}
	fill := &srd521.DoorObjectFill{Objects: []uuid.UUID{}}
	complete := false
	fill.Complete = &complete
	if len(parts) == 2 && parts[1] == "none" {
		return nil, fill, true
	}
	if len(parts) != 3 || parts[1] != "partial" && parts[1] != "full" {
		return nil, nil, false
	}
	complete = parts[1] == "full"
	for _, word := range strings.Split(parts[2], ",") {
		id, err := uuid.Parse(word)
		if err != nil || id == uuid.Nil {
			return nil, nil, false
		}
		fill.Objects = append(fill.Objects, id)
	}
	return nil, fill, true
}
