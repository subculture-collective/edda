package srd521

// Animal Messenger (SRD 5.2.1 PDF p. 108). Rulings state the Beast, the visited
// destination, the recipient's description and the message, and later who
// heard it: no travel or recipient is inferred.
const (
	AnimalMessengerSpell = "animal-messenger"
	// MessengerJourney settles the journeys that have ended.
	MessengerJourney = "journey"

	MessengerRangeFeet = 30
	MessengerWords     = 25
	MessengerMiles     = 25
	MessengerFlyMiles  = 50
	// MessengersKey holds the caster's journeys in its own stats.
	MessengersKey = "srd521_messengers"

	MessengerTravelling = "travelling"
	MessengerDelivered  = "delivered"
	MessengerLost       = "lost"
)

// MessengerSeconds is how long the spell lasts: 24 hours, and 48 more for each
// slot level above 2. A Ritual casts at level 2.
func MessengerSeconds(slot int) int { return 86400 + max(0, slot-2)*2*86400 }

// Messenger is one Beast's journey.
type Messenger struct {
	CastID        string `json:"cast_id"`
	BeastID       string `json:"beast_id"`
	Beast         string `json:"beast"`
	OriginID      string `json:"origin_id"`
	DestinationID string `json:"destination_id"`
	Destination   string `json:"destination"`
	Recipient     string `json:"recipient"`
	Message       string `json:"message"`
	Miles         int    `json:"miles"`
	Flies         bool   `json:"flies"`
	StartedAt     int    `json:"started_at"`
	ExpiresAt     int    `json:"expires_at"`
	Status        string `json:"status"`
}

// ArrivesAt is the campaign second the Beast reaches its destination.
func (m Messenger) ArrivesAt() int {
	rate := MessengerMiles
	if m.Flies {
		rate = MessengerFlyMiles
	}
	return m.StartedAt + (m.Miles*86400+rate-1)/rate
}

// Settle is how the journey stands at now, given whether a creature matching
// the description is ruled to be at the destination. It returns "" while the
// journey goes on.
func (m Messenger) Settle(now int, recipient bool) string {
	arrives := m.ArrivesAt()
	switch {
	case m.Status != MessengerTravelling:
		return ""
	case recipient && arrives <= now && arrives <= m.ExpiresAt:
		return MessengerDelivered
	case now >= m.ExpiresAt:
		return MessengerLost
	}
	return ""
}
