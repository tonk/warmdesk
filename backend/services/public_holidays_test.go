package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPublicHolidays(t *testing.T) {
	nl, ok := PublicHolidays("nl", 2027)
	require.True(t, ok)
	dates := map[string]string{}
	for _, h := range nl {
		dates[h.Date.Format("2006-01-02")] = h.Name
	}
	assert.Contains(t, dates, "2027-01-01", "New Year")
	assert.Contains(t, dates, "2027-03-28", "Easter Sunday 2027")
	assert.Contains(t, dates, "2027-04-27", "King's Day")
	assert.Contains(t, dates, "2027-12-25", "Christmas")

	uk, ok := PublicHolidays("en", 2027)
	require.True(t, ok)
	assert.NotEmpty(t, uk)

	_, ok = PublicHolidays("xx", 2027)
	assert.False(t, ok)
}

func TestPublicHolidaysDutchLiberationDay(t *testing.T) {
	for year, want := range map[int]bool{2020: true, 2025: true, 2026: false, 2029: false, 2030: true} {
		holidays, ok := PublicHolidays("nl", year)
		require.True(t, ok)
		found := false
		for _, h := range holidays {
			if h.Name == "Bevrijdingsdag" {
				found = true
			}
		}
		assert.Equal(t, want, found, "Liberation Day in %d", year)
	}
}
