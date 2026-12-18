package srd521

// GoodberryReceipt only states the effect owed to this actor. The item UUID
// and source linkage live in the private generated-item ledger, not this text.
type GoodberryReceipt struct {
	HPBefore       int  `json:"hp_before,omitempty"`
	HPAfter        int  `json:"hp_after,omitempty"`
	NourishedUntil int  `json:"nourished_until,omitempty"`
	Transferred    bool `json:"transferred,omitempty"`
}

// CoversGoodberryDay answers whether the union of actual nourishment
// intervals covers a complete day. Adjacency counts; overlaps do not stack
// into extra time. Every start is a real consumption second, already sorted.
func CoversGoodberryDay(start, end int, consumed []int) bool {
	if start < 0 || end-start != GoodberrySeconds {
		return false
	}
	cursor := start
	for _, n := range consumed {
		if n < 0 || n > cursor {
			continue
		}
		cursor = max(cursor, n+GoodberrySeconds)
		if cursor >= end {
			return true
		}
	}
	return false
}
