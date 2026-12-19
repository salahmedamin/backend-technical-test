package http

import (
	"fmt"
	"strconv"
	"strings"
)

// price is an amount in cents, exposed by the API as a decimal number of euros: 1999 is written 19.99.
//
// Conversions work on the decimal text and never go through a float64, where 19.99*100 is 1998.9999999999998.
type price int64

// String returns the amount in euros, always with two decimals.
func (p price) String() string {
	digits := strconv.FormatInt(int64(p), 10)

	sign := ""
	if digits[0] == '-' {
		sign, digits = "-", digits[1:]
	}

	if len(digits) < 3 {
		digits = strings.Repeat("0", 3-len(digits)) + digits
	}

	return sign + digits[:len(digits)-2] + "." + digits[len(digits)-2:]
}

// MarshalJSON writes the price as a JSON number.
func (p price) MarshalJSON() ([]byte, error) {
	return []byte(p.String()), nil
}

// UnmarshalJSON reads the price from a JSON number.
func (p *price) UnmarshalJSON(data []byte) error {
	raw := string(data)
	if raw == "null" {
		return nil
	}

	parsed, err := parsePrice(raw)
	if err != nil {
		return err
	}

	*p = parsed

	return nil
}

// parsePrice reads an amount in euros. Amounts that are not a whole number of cents are rejected rather than silently rounded.
func parsePrice(raw string) (price, error) {
	units, decimals, hasDecimals := strings.Cut(raw, ".")
	if units == "" || units == "-" || (hasDecimals && decimals == "") {
		return 0, fmt.Errorf("price %q is not a decimal number", raw)
	}

	decimals = strings.TrimRight(decimals, "0")
	if len(decimals) > 2 {
		return 0, fmt.Errorf("price %q has more than two decimals", raw)
	}

	cents, err := strconv.ParseInt(units+decimals+strings.Repeat("0", 2-len(decimals)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("price %q is not a valid amount", raw)
	}

	return price(cents), nil
}
