package srd521

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// Coins follow SRD 5.2.1 p. 89 (Coins). Every amount is an integer number of
// Copper Pieces. The source states relative worth, not an exchange service, so
// nothing here turns one denomination into another: a payment names the exact
// coins handed over and the exact coins returned.

// Coin values in Copper Pieces.
const (
	CopperValueCP   = 1
	SilverValueCP   = 10
	ElectrumValueCP = 50
	GoldValueCP     = 100
	PlatinumValueCP = 1000
)

// CoinsPerPound is the number of coins, of any denominations, that weigh one
// pound.
const CoinsPerPound = 50

// MaxCoinCount bounds one denomination's count, so that no value, price or
// weight can overflow. MaxCoinPriceCP bounds a price.
const (
	MaxCoinCount   = 1_000_000_000
	MaxCoinPriceCP = 1_000_000_000_000
)

// CoinSourceID cites the coin rules.
const CoinSourceID = "srd-5.2.1:content/equipment/coins"

// Coins is a count of each denomination: a holding, or the coins of one
// payment.
type Coins struct {
	CP int64 `json:"cp"`
	SP int64 `json:"sp"`
	EP int64 `json:"ep"`
	GP int64 `json:"gp"`
	PP int64 `json:"pp"`
}

type coinDenomination struct {
	name  string
	value int64
	count func(*Coins) *int64
}

// coinDenominations lists the five coins from the most to the least valuable,
// the order amounts are written in.
var coinDenominations = []coinDenomination{
	{"pp", PlatinumValueCP, func(c *Coins) *int64 { return &c.PP }},
	{"gp", GoldValueCP, func(c *Coins) *int64 { return &c.GP }},
	{"ep", ElectrumValueCP, func(c *Coins) *int64 { return &c.EP }},
	{"sp", SilverValueCP, func(c *Coins) *int64 { return &c.SP }},
	{"cp", CopperValueCP, func(c *Coins) *int64 { return &c.CP }},
}

// CoinDenominationNames lists the denomination keys, most valuable first.
func CoinDenominationNames() []string {
	names := make([]string, len(coinDenominations))
	for i, d := range coinDenominations {
		names[i] = d.name
	}
	return names
}

func coinDenominationNamed(name string) (coinDenomination, bool) {
	for _, d := range coinDenominations {
		if d.name == name {
			return d, true
		}
	}
	return coinDenomination{}, false
}

// Count returns one denomination's count.
func (c Coins) Count(denomination string) (int64, bool) {
	d, ok := coinDenominationNamed(denomination)
	if !ok {
		return 0, false
	}
	return *d.count(&c), true
}

// ErrCoinCount reports a negative or overflowing coin count.
var ErrCoinCount = errors.New("each coin count must be a whole number from 0 to 1,000,000,000")

// Validate refuses a negative or overflowing count.
func (c Coins) Validate() error {
	for _, d := range coinDenominations {
		if n := *d.count(&c); n < 0 || n > MaxCoinCount {
			return ErrCoinCount
		}
	}
	return nil
}

// ValueCP is the coins' total worth in Copper Pieces.
func (c Coins) ValueCP() (int64, error) {
	if err := c.Validate(); err != nil {
		return 0, err
	}
	var total int64
	for _, d := range coinDenominations {
		total += *d.count(&c) * d.value
	}
	return total, nil
}

// Total is the number of coins of all denominations.
func (c Coins) Total() int64 { return c.CP + c.SP + c.EP + c.GP + c.PP }

// WeightPounds is the exact weight as a reduced fraction of a pound. Nothing is
// rounded.
func (c Coins) WeightPounds() (numerator, denominator int64) {
	numerator, denominator = c.Total(), CoinsPerPound
	a, b := numerator, denominator
	for b != 0 {
		a, b = b, a%b
	}
	if a == 0 {
		return 0, 1
	}
	return numerator / a, denominator / a
}

// IsZero reports whether no coin is counted.
func (c Coins) IsZero() bool { return c == Coins{} }

// String writes the counted coins, for example "2 PP, 5 GP".
func (c Coins) String() string {
	parts := []string{}
	for _, d := range coinDenominations {
		if n := *d.count(&c); n != 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, strings.ToUpper(d.name)))
		}
	}
	if len(parts) == 0 {
		return "no coins"
	}
	return strings.Join(parts, ", ")
}

// FormatCoinValue writes an amount in Copper Pieces in Gold, Silver and Copper,
// for example "7 GP, 5 SP". It describes a price; it exchanges no coins.
func FormatCoinValue(cp int64) string { return CoinsWorth(cp).String() }

// CoinsWorth is an amount in the fewest Gold, Silver and Copper Pieces, the
// coins people usually trade in.
func CoinsWorth(cp int64) Coins {
	return Coins{GP: cp / GoldValueCP, SP: cp % GoldValueCP / SilverValueCP, CP: cp % SilverValueCP}
}

// SuggestPayment picks coins of the holding for a price: the exact amount when
// the holding can make it, and otherwise a little more with change. It reports
// false when the holding is worth less than the price.
func (c Coins) SuggestPayment(priceCP int64) (paid, change Coins, ok bool) {
	if worth, err := c.ValueCP(); err != nil || priceCP <= 0 || worth < priceCP {
		return Coins{}, Coins{}, false
	}
	// Every denomination is worth a whole number of the next one down, so taking
	// the largest first finds the exact amount whenever there is one.
	owed := priceCP
	for _, d := range coinDenominations {
		n := min(*d.count(&c), owed/d.value)
		*d.count(&paid) = n
		owed -= n * d.value
	}
	if owed == 0 {
		return paid, Coins{}, true
	}
	// Any coin still in the holding covers the rest. The smallest one leaves the
	// least change, and a coin the change would give back stays in the holding.
	var over int64
	for _, d := range slices.Backward(coinDenominations) {
		if *d.count(&c) > *d.count(&paid) {
			*d.count(&paid)++
			over = d.value - owed
			break
		}
	}
	for _, d := range slices.Backward(coinDenominations) {
		n := min(*d.count(&paid), over/d.value)
		*d.count(&paid) -= n
		over -= n * d.value
	}
	return paid, CoinsWorth(over), true
}

// UnmarshalJSON accepts only the five denomination members, each a whole,
// non-negative JSON integer. An omitted denomination counts zero.
func (c *Coins) UnmarshalJSON(data []byte) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return errors.New("coins must be an object of denomination counts")
	}
	var out Coins
	seen := map[string]bool{}
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		name, _ := token.(string)
		denomination, ok := coinDenominationNamed(name)
		if !ok || seen[name] {
			return fmt.Errorf("unknown or repeated coin denomination %q", name)
		}
		seen[name] = true
		var raw json.RawMessage
		if err := d.Decode(&raw); err != nil {
			return err
		}
		n, err := ParseCoinCount(string(raw))
		if err != nil {
			return err
		}
		*denomination.count(&out) = n
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("coins must be one object")
	}
	*c = out
	return nil
}

// ParseCoinCount reads one whole count written with digits only: no sign,
// fraction, exponent, quote or boolean.
func ParseCoinCount(text string) (int64, error) {
	if text == "" || strings.Trim(text, "0123456789") != "" || len(text) > 1 && text[0] == '0' {
		return 0, ErrCoinCount
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil || n > MaxCoinCount {
		return 0, ErrCoinCount
	}
	return n, nil
}

// ParseCoins reads coins written as "2pp,5gp". "" counts none.
func ParseCoins(text string) (Coins, error) {
	var out Coins
	if text == "" {
		return out, nil
	}
	seen := []string{}
	for _, part := range strings.Split(strings.ToLower(text), ",") {
		part = strings.TrimSpace(part)
		if len(part) < 3 {
			return Coins{}, fmt.Errorf("write coins as a count and a denomination, such as 15gp, not %q", part)
		}
		name := part[len(part)-2:]
		denomination, ok := coinDenominationNamed(name)
		if !ok || slices.Contains(seen, name) {
			return Coins{}, fmt.Errorf("unknown or repeated coin denomination in %q", part)
		}
		seen = append(seen, name)
		n, err := ParseCoinCount(strings.TrimSpace(part[:len(part)-2]))
		if err != nil {
			return Coins{}, err
		}
		*denomination.count(&out) = n
	}
	return out, nil
}

// Pay returns the holding after the payer hands over paid and receives change.
// The two must differ by exactly the price, and the holding must contain every
// coin handed over.
func (c Coins) Pay(priceCP int64, paid, change Coins) (Coins, error) {
	if priceCP <= 0 || priceCP > MaxCoinPriceCP {
		return Coins{}, errors.New("a payment needs a positive price")
	}
	if err := c.Validate(); err != nil {
		return Coins{}, err
	}
	paidCP, err := paid.ValueCP()
	if err != nil {
		return Coins{}, err
	}
	changeCP, err := change.ValueCP()
	if err != nil {
		return Coins{}, err
	}
	if paidCP-changeCP != priceCP {
		return Coins{}, fmt.Errorf("coins handed over minus coins returned must equal the price of %s; they make %s", FormatCoinValue(priceCP), FormatCoinValue(max(0, paidCP-changeCP)))
	}
	out := c
	for _, d := range coinDenominations {
		have, give := *d.count(&out), *d.count(&paid)
		if give > have {
			return Coins{}, fmt.Errorf("the holding has %d %s, not %d; no denomination is exchanged", have, strings.ToUpper(d.name), give)
		}
		*d.count(&out) = have - give + *d.count(&change)
	}
	if err := out.Validate(); err != nil {
		return Coins{}, err
	}
	return out, nil
}

// Credit returns the holding with exactly the received coins added.
func (c Coins) Credit(received Coins) (Coins, error) {
	if err := c.Validate(); err != nil {
		return Coins{}, err
	}
	if err := received.Validate(); err != nil {
		return Coins{}, err
	}
	if received.IsZero() {
		return Coins{}, errors.New("a credit names the coins received")
	}
	out := c
	for _, d := range coinDenominations {
		*d.count(&out) += *d.count(&received)
	}
	if err := out.Validate(); err != nil {
		return Coins{}, err
	}
	return out, nil
}

// CoinTender is the exact coins one confirmed action names. A purchase or
// charge names the coins handed over and any change returned; a sale names the
// coins received.
type CoinTender struct {
	Paid     Coins `json:"paid"`
	Change   Coins `json:"change"`
	Received Coins `json:"received"`
}
