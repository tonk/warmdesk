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
		net := 0
		for _, d := range m.Days {
			net += d.NetBookedMinutes
		}
		require.Equal(t, m.NetBookedMinutes, net)
		require.Equal(t, m.NetBookedMinutes-m.NormMinutes, m.NetDiffMinutes)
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
	require.Equal(t, 585-(105-30), mon.NetBookedMinutes, "booked minus the travel's own time")
	require.Equal(t, 60, sat.NetBookedMinutes)
	require.Equal(t, 510, o.Months[2].NetBookedMinutes-o.Months[2].Days[27].NetBookedMinutes)
	require.Equal(t, o.Total.BookedMinutes-(o.Total.TravelMinutes-o.Total.TravelDeclarableMinutes), o.Total.NetBookedMinutes)
	require.Equal(t, 510-480, mon.NetDiffMinutes, "net booked minus the norm")
	require.Equal(t, 60, sat.NetDiffMinutes, "no norm on a Saturday")
	require.Equal(t, o.Total.NetBookedMinutes-o.Total.NormMinutes, o.Total.NetDiffMinutes)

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

// Every travel month lists its days with travel or kilometres; they add up
// to the month, carry the customers and the travel routes with direction.
func TestOverviewTravelMonthDays(t *testing.T) {
	f := setupOverview(t)
	defer f.cleanup()

	f.add(t, models.TimeEntry{CustomerID: &f.acme.ID, ProjectID: &f.travel.ID, Date: day("2026-03-30"), Minutes: 90, Description: "Python - Plaats - Heen", Distance: fp(95)})
	f.add(t, models.TimeEntry{CustomerID: &f.acme.ID, ProjectID: &f.travel.ID, Date: day("2026-03-30"), Minutes: 105, Description: "Python - Plaats - Terug", Distance: fp(95)})
	f.add(t, models.TimeEntry{CustomerID: &f.acme.ID, ProjectID: &f.teach.ID, Date: day("2026-03-30"), Minutes: 480}) // no km: not counted
	f.add(t, models.TimeEntry{CustomerID: &f.acme.ID, ProjectID: &f.teach.ID, Date: day("2026-03-02"), Minutes: 480, Description: "Lesgeven", Distance: fp(12.5)})

	var o TravelOverview
	require.Equal(t, http.StatusOK, f.get(t, GetOverviewTravel, "?year=2026", &o))
	for _, m := range o.Months {
		require.NotNil(t, m.PerDay, "month %d", m.Month)
		var mins, own, decl, entries int
		var km float64
		for _, d := range m.PerDay {
			mins += d.TotalMinutes
			own += d.OwnMinutes
			decl += d.DeclarableMinutes
			entries += d.Entries
			km += d.Distance
		}
		require.Equal(t, m.TotalMinutes, mins)
		require.Equal(t, m.OwnMinutes, own)
		require.Equal(t, m.DeclarableMinutes, decl)
		require.Equal(t, m.Entries, entries)
		require.Equal(t, m.Distance, km)
	}

	mar := o.Months[2].PerDay
	require.Len(t, mar, 2)
	require.Equal(t, "2026-03-02", mar[0].Date) // date order
	require.Equal(t, 0, mar[0].Entries, "only the kilometres of a work entry")
	require.Equal(t, 12.5, mar[0].Distance)
	require.Empty(t, mar[0].Routes, "routes come from travel entries only")
	require.Equal(t, []string{"Acme"}, mar[0].Customers)

	d := mar[1]
	require.Equal(t, 2, d.Entries)
	require.Equal(t, 195, d.TotalMinutes)
	require.Equal(t, 190.0, d.Distance)
	require.Equal(t, []travelDayRoute{{"Python - Plaats", "out"}, {"Python - Plaats", "back"}}, d.Routes)
	require.Empty(t, o.Months[0].PerDay)

	// Booked time, net booked and net difference come from the Norm overview:
	// all booked time, not only travel.
	var n NormOverview
	require.Equal(t, http.StatusOK, f.get(t, GetOverviewNorm, "?year=2026", &n))
	require.Equal(t, n.Total.NetBookedMinutes, o.Net.NetBookedMinutes)
	require.Equal(t, n.Total.NetDiffMinutes, o.Net.NetDiffMinutes)
	require.Equal(t, n.Months[2].NetDiffMinutes, o.Months[2].NetDiffMinutes)
	// 30 March: 480 teaching + 195 travel - (75+75) own time = 525, norm 480
	require.Equal(t, 675, d.BookedMinutes)
	require.Equal(t, 525, d.NetBookedMinutes)
	require.Equal(t, 45, d.NetDiffMinutes)
	require.Equal(t, 480, d.NormMinutes)
}

// The Travel PDF gets a page per month with travel or kilometres with
// ?months=1, and none for months without.
func TestOverviewTravelPDFMonths(t *testing.T) {
	f := setupOverview(t)
	defer f.cleanup()
	f.add(t, models.TimeEntry{CustomerID: &f.acme.ID, ProjectID: &f.travel.ID, Date: day("2026-03-30"), Minutes: 90, Description: "Python - Plaats - Heen", Distance: fp(95)})
	f.add(t, models.TimeEntry{CustomerID: &f.acme.ID, ProjectID: &f.teach.ID, Date: day("2026-06-02"), Minutes: 480, Distance: fp(12)})

	pages := regexp.MustCompile(`/Type /Page\b[^s]`)
	render := func(q string) int {
		c, w := ginTestContext(t, http.MethodGet, "/x?year=2026&lang=nl"+q, "")
		c.Set(middleware.ContextUserID, f.user.ID)
		c.Set(middleware.ContextGlobalRole, "member")
		GetOverviewTravelPDF(c)
		require.Equal(t, http.StatusOK, w.Code)
		return len(pages.FindAll(w.Body.Bytes(), -1))
	}
	year := render("")
	require.Equal(t, year+2, render("&months=1"), "March and June only")
}

func TestTravelDayRoutes(t *testing.T) {
	lb := overviewPDFLabelsFromLang("en")
	require.Equal(t, "A - B (Outbound, Return); C", travelDayRoutes(lb, []travelDayRoute{
		{"A - B", "out"}, {"C", ""}, {"A - B", "back"},
	}))
}
