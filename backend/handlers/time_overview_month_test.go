package handlers

import (
	"net/http"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tonk/warmdesk/middleware"
	"github.com/tonk/warmdesk/models"
)

// Every month of the Norm overview carries its days, and they add up to the
// month: norm only on norm days, holiday entries free, travel part of worked.
func TestOverviewNormMonthDays(t *testing.T) {
	f := setupOverview(t)
	defer f.cleanup()

	f.add(t, models.TimeEntry{Date: day("2026-04-27"), IsHoliday: true, Description: "Koningsdag"})
	f.add(t, models.TimeEntry{CustomerID: &f.acme.ID, ProjectID: &f.teach.ID, Date: day("2026-03-30"), Minutes: 480, Distance: fp(10)})
	f.add(t, models.TimeEntry{CustomerID: &f.acme.ID, ProjectID: &f.travel.ID, Date: day("2026-03-30"), Minutes: 105, Distance: fp(42.5)})
	f.add(t, models.TimeEntry{CustomerID: &f.acme.ID, ProjectID: &f.teach.ID, Date: day("2026-03-28"), Minutes: 60}) // Saturday
	f.add(t, models.TimeEntry{CustomerID: &f.acme.ID, ProjectID: &f.sick.ID, Date: day("2026-04-01"), Minutes: 480})
	f.add(t, models.TimeEntry{CustomerID: &f.acme.ID, ProjectID: &f.vacation.ID, Date: day("2026-12-24"), Minutes: 480})

	var o NormOverview
	require.Equal(t, http.StatusOK, f.get(t, GetOverviewNorm, "?year=2026", &o))
	require.Nil(t, o.Total.Days, "the year total has no days")

	days := 0
	for _, m := range o.Months {
		days += len(m.Days)
		var norm, worked, travel, decl, sick, vac, booked int
		var km float64
		normDays := 0
		for _, d := range m.Days {
			norm += d.NormMinutes
			worked += d.WorkedMinutes
			travel += d.TravelMinutes
			decl += d.TravelDeclarableMinutes
			sick += d.SickMinutes
			vac += d.VacationMinutes
			booked += d.BookedMinutes
			km += d.Distance
			if d.NormDay {
				normDays++
			}
			require.Equal(t, d.BookedMinutes-d.NormMinutes, d.DiffMinutes, d.Date)
		}
		require.Equal(t, m.NormMinutes, norm, "month %d", m.Month)
		require.Equal(t, m.NormDays, normDays, "month %d", m.Month)
		require.Equal(t, m.WorkedMinutes, worked)
		require.Equal(t, m.TravelMinutes, travel)
		require.Equal(t, m.TravelDeclarableMinutes, decl)
		require.Equal(t, m.SickMinutes, sick)
		require.Equal(t, m.VacationMinutes, vac)
		require.Equal(t, m.BookedMinutes, booked)
		require.Equal(t, m.Distance, km)
	}
	require.Equal(t, 365, days)

	mar := o.Months[2]
	require.Len(t, mar.Days, 31)
	sat := mar.Days[27] // 2026-03-28
	require.Equal(t, "2026-03-28", sat.Date)
	require.True(t, sat.Weekend)
	require.False(t, sat.NormDay)
	require.Equal(t, 60, sat.DiffMinutes, "weekend work has no norm")
	mon := mar.Days[29] // 2026-03-30
	require.Equal(t, 2, mon.Entries)
	require.Equal(t, 585, mon.WorkedMinutes)
	require.Equal(t, 30, mon.TravelDeclarableMinutes)
	require.Equal(t, 52.5, mon.Distance)
	require.Equal(t, 105, mon.DiffMinutes)

	kd := o.Months[3].Days[26] // 2026-04-27
	require.True(t, kd.Holiday)
	require.False(t, kd.NormDay)
	require.Equal(t, 0, kd.NormMinutes)
	require.True(t, o.Months[11].Days[23].Planned) // 24 Dec, after "today" (17 Nov)
}

// The Norm PDF has one page by default and gets a page per month with
// ?months=1.
func TestOverviewNormPDFMonths(t *testing.T) {
	f := setupOverview(t)
	defer f.cleanup()
	f.add(t, models.TimeEntry{CustomerID: &f.acme.ID, ProjectID: &f.teach.ID, Date: day("2026-03-30"), Minutes: 480})

	pages := regexp.MustCompile(`/Type /Page\b[^s]`)
	render := func(q string) int {
		c, w := ginTestContext(t, http.MethodGet, "/x?year=2026&lang=nl"+q, "")
		c.Set(middleware.ContextUserID, f.user.ID)
		c.Set(middleware.ContextGlobalRole, "member")
		GetOverviewNormPDF(c)
		require.Equal(t, http.StatusOK, w.Code)
		return len(pages.FindAll(w.Body.Bytes(), -1))
	}
	year := render("")
	require.Equal(t, 1, year)
	require.Equal(t, year+12, render("&months=1"))
}
