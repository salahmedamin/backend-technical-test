package http

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrice_JSON(t *testing.T) {
	t.Run("writes cents as euros and reads them back", func(t *testing.T) {
		for cents, want := range map[price]string{
			0:             "0.00",
			5:             "0.05",
			50:            "0.50",
			1999:          "19.99",
			12000:         "120.00",
			-5:            "-0.05",
			-1999:         "-19.99",
			math.MaxInt64: "92233720368547758.07",
			math.MinInt64: "-92233720368547758.08",
		} {
			got, err := json.Marshal(cents)
			require.NoError(t, err)
			assert.Equal(t, want, string(got))

			var back price
			require.NoError(t, json.Unmarshal(got, &back))
			assert.Equal(t, cents, back)
		}
	})

	t.Run("reads every way to write an amount", func(t *testing.T) {
		for raw, want := range map[string]price{
			"120":      12000,
			"120.5":    12050,
			"19.99":    1999,
			"19.99000": 1999,
			"-0.5":     -50,
			"null":     0,
		} {
			var got price
			require.NoError(t, json.Unmarshal([]byte(raw), &got), raw)
			assert.Equal(t, want, got, raw)
		}
	})

	t.Run("never loses a cent", func(t *testing.T) {
		for cents := price(0); cents <= 100_000; cents++ {
			got, err := parsePrice(cents.String())
			require.NoError(t, err)
			require.Equal(t, cents, got)
		}
	})

	t.Run("rejects invalid amounts", func(t *testing.T) {
		for _, raw := range []string{`19.999`, `"19.99"`, `1e3`, `1.5e1`, `true`, `{}`, `92233720368547758.08`} {
			var got price
			assert.Error(t, json.Unmarshal([]byte(raw), &got), raw)
		}
	})
}

func TestParsePrice_RejectsInvalidQueryValues(t *testing.T) {
	for _, raw := range []string{"", "-", ".", ".5", "5.", "abc", "NaN", "1.2.3", "1.-5", "1 0", "1_000"} {
		_, err := parsePrice(raw)
		assert.Error(t, err, raw)
	}
}
