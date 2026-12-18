package handlers

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/models"
)

// GetMetrics GET /api/v1/metrics — Prometheus-format metrics.
// Requires admin or metrics global role (enforced by MetricsAuth middleware).
func GetMetrics(c *gin.Context) {
	all := loadAllSettings()
	// The first database error fails the scrape (503) instead of exporting
	// zeros, so monitoring sees "down" rather than an empty system.
	var dbErr error

	var projects []models.Project
	dbErr = firstErr(dbErr, database.DB.Where("is_archived = ? AND deleted_at IS NULL", false).Find(&projects).Error)

	var buf strings.Builder

	// warmdesk_projects_total
	fmt.Fprintf(&buf, "# HELP warmdesk_projects_total Number of active (non-archived) projects\n")
	fmt.Fprintf(&buf, "# TYPE warmdesk_projects_total gauge\n")
	fmt.Fprintf(&buf, "warmdesk_projects_total %d\n", len(projects))

	// warmdesk_columns_total per project
	fmt.Fprintf(&buf, "\n# HELP warmdesk_columns_total Number of columns per project\n")
	fmt.Fprintf(&buf, "# TYPE warmdesk_columns_total gauge\n")
	for _, p := range projects {
		var count int64
		dbErr = firstErr(dbErr, database.DB.Model(&models.Column{}).Where("project_id = ?", p.ID).Count(&count).Error)
		fmt.Fprintf(&buf, "warmdesk_columns_total{project=%q,project_name=%q} %d\n", p.Slug, p.Name, count)
	}

	// warmdesk_cards_total per column, by status
	fmt.Fprintf(&buf, "\n# HELP warmdesk_cards_total Number of cards per column and status\n")
	fmt.Fprintf(&buf, "# TYPE warmdesk_cards_total gauge\n")
	for _, p := range projects {
		var columns []models.Column
		dbErr = firstErr(dbErr, database.DB.Where("project_id = ?", p.ID).Find(&columns).Error)
		for _, col := range columns {
			var open, closed int64
			dbErr = firstErr(dbErr, database.DB.Model(&models.Card{}).
				Where("column_id = ? AND closed = false AND deleted_at IS NULL", col.ID).
				Count(&open).Error)
			dbErr = firstErr(dbErr, database.DB.Model(&models.Card{}).
				Where("column_id = ? AND closed = true AND deleted_at IS NULL", col.ID).
				Count(&closed).Error)
			fmt.Fprintf(&buf, "warmdesk_cards_total{project=%q,column=%q,status=\"open\"} %d\n",
				p.Slug, col.Name, open)
			fmt.Fprintf(&buf, "warmdesk_cards_total{project=%q,column=%q,status=\"closed\"} %d\n",
				p.Slug, col.Name, closed)
		}
	}

	// warmdesk_users_total — active and inactive counts per global role
	fmt.Fprintf(&buf, "\n# HELP warmdesk_users_total Number of users per global role and active state\n")
	fmt.Fprintf(&buf, "# TYPE warmdesk_users_total gauge\n")
	for _, role := range []string{"admin", "user", "viewer", "metrics", "backup", "apidocs", "customer"} {
		var active, inactive int64
		dbErr = firstErr(dbErr, database.DB.Model(&models.User{}).Where("global_role = ? AND is_active = true AND deleted_at IS NULL", role).Count(&active).Error)
		dbErr = firstErr(dbErr, database.DB.Model(&models.User{}).Where("global_role = ? AND is_active = false AND deleted_at IS NULL", role).Count(&inactive).Error)
		fmt.Fprintf(&buf, "warmdesk_users_total{role=%q,active=\"true\"} %d\n", role, active)
		fmt.Fprintf(&buf, "warmdesk_users_total{role=%q,active=\"false\"} %d\n", role, inactive)
	}

	// warmdesk_customers_total
	var customerTotal int64
	dbErr = firstErr(dbErr, database.DB.Model(&models.Customer{}).Count(&customerTotal).Error)
	fmt.Fprintf(&buf, "\n# HELP warmdesk_customers_total Total number of customers\n")
	fmt.Fprintf(&buf, "# TYPE warmdesk_customers_total gauge\n")
	fmt.Fprintf(&buf, "warmdesk_customers_total %d\n", customerTotal)

	// warmdesk_tickets_total — by status and by priority
	fmt.Fprintf(&buf, "\n# HELP warmdesk_tickets_total Number of tickets by status\n")
	fmt.Fprintf(&buf, "# TYPE warmdesk_tickets_total gauge\n")
	for _, status := range []string{"new", "open", "in_progress", "pending", "resolved", "pending_close", "closed"} {
		var count int64
		dbErr = firstErr(dbErr, database.DB.Model(&models.Ticket{}).Where("status = ?", status).Count(&count).Error)
		fmt.Fprintf(&buf, "warmdesk_tickets_total{status=%q} %d\n", status, count)
	}

	fmt.Fprintf(&buf, "\n# HELP warmdesk_tickets_by_priority_total Number of open tickets by priority\n")
	fmt.Fprintf(&buf, "# TYPE warmdesk_tickets_by_priority_total gauge\n")
	for _, pri := range []string{"low", "medium", "high", "critical"} {
		var count int64
		dbErr = firstErr(dbErr, database.DB.Model(&models.Ticket{}).
			Where("priority = ? AND status NOT IN ('closed','pending_close','resolved')", pri).
			Count(&count).Error)
		fmt.Fprintf(&buf, "warmdesk_tickets_by_priority_total{priority=%q} %d\n", pri, count)
	}

	// warmdesk_sla_breaches_total — response and resolution breaches on open tickets
	var respBreaches, resolBreaches int64
	dbErr = firstErr(dbErr, database.DB.Model(&models.Ticket{}).
		Where("sla_response_breached = true AND status NOT IN ('closed','pending_close','resolved')").
		Count(&respBreaches).Error)
	dbErr = firstErr(dbErr, database.DB.Model(&models.Ticket{}).
		Where("sla_resolution_breached = true AND status NOT IN ('closed','pending_close','resolved')").
		Count(&resolBreaches).Error)
	fmt.Fprintf(&buf, "\n# HELP warmdesk_sla_breaches_total Number of open tickets currently breaching SLA\n")
	fmt.Fprintf(&buf, "# TYPE warmdesk_sla_breaches_total gauge\n")
	fmt.Fprintf(&buf, "warmdesk_sla_breaches_total{type=\"response\"} %d\n", respBreaches)
	fmt.Fprintf(&buf, "warmdesk_sla_breaches_total{type=\"resolution\"} %d\n", resolBreaches)

	// warmdesk_major_incidents_open / warmdesk_ticket_mttr_seconds — tickets
	// resolved in the last 30 days.
	var majorOpen int64
	dbErr = firstErr(dbErr, database.DB.Model(&models.Ticket{}).
		Where("is_major_incident = ? AND status NOT IN ('closed','pending_close','resolved')", true).
		Count(&majorOpen).Error)
	fmt.Fprintf(&buf, "\n# HELP warmdesk_major_incidents_open Number of open major incidents\n")
	fmt.Fprintf(&buf, "# TYPE warmdesk_major_incidents_open gauge\n")
	fmt.Fprintf(&buf, "warmdesk_major_incidents_open %d\n", majorOpen)

	var recent []models.Ticket
	dbErr = firstErr(dbErr, database.DB.Select("created_at", "resolved_at", "sla_resolution_deadline", "sla_resolution_breached").
		Where("resolved_at IS NOT NULL AND resolved_at >= ? AND (is_spam = ? OR is_spam IS NULL)", time.Now().AddDate(0, 0, -30), false).
		Find(&recent).Error)
	var mttrSum float64
	var slaN, slaMet int
	for _, t := range recent {
		mttrSum += t.ResolvedAt.Sub(t.CreatedAt).Seconds()
		if t.SlaResolutionDeadline != nil {
			slaN++
			if !t.SlaResolutionBreached {
				slaMet++
			}
		}
	}
	fmt.Fprintf(&buf, "\n# HELP warmdesk_ticket_mttr_seconds Mean time to resolve, tickets resolved in the last 30 days\n")
	fmt.Fprintf(&buf, "# TYPE warmdesk_ticket_mttr_seconds gauge\n")
	if len(recent) > 0 {
		fmt.Fprintf(&buf, "warmdesk_ticket_mttr_seconds %.0f\n", mttrSum/float64(len(recent)))
	} else {
		fmt.Fprintf(&buf, "warmdesk_ticket_mttr_seconds 0\n")
	}
	fmt.Fprintf(&buf, "\n# HELP warmdesk_ticket_resolution_sla_ratio Share of tickets resolved within SLA, last 30 days\n")
	fmt.Fprintf(&buf, "# TYPE warmdesk_ticket_resolution_sla_ratio gauge\n")
	if slaN > 0 {
		fmt.Fprintf(&buf, "warmdesk_ticket_resolution_sla_ratio %.4f\n", float64(slaMet)/float64(slaN))
	} else {
		fmt.Fprintf(&buf, "warmdesk_ticket_resolution_sla_ratio 1\n")
	}

	// warmdesk_ticket_messages_total — public vs private
	var publicMsgs, privateMsgs int64
	dbErr = firstErr(dbErr, database.DB.Model(&models.TicketMessage{}).Where("is_private = false OR is_private IS NULL").Count(&publicMsgs).Error)
	dbErr = firstErr(dbErr, database.DB.Model(&models.TicketMessage{}).Where("is_private = true").Count(&privateMsgs).Error)
	fmt.Fprintf(&buf, "\n# HELP warmdesk_ticket_messages_total Total ticket messages by visibility\n")
	fmt.Fprintf(&buf, "# TYPE warmdesk_ticket_messages_total gauge\n")
	fmt.Fprintf(&buf, "warmdesk_ticket_messages_total{visibility=\"public\"} %d\n", publicMsgs)
	fmt.Fprintf(&buf, "warmdesk_ticket_messages_total{visibility=\"private\"} %d\n", privateMsgs)

	// warmdesk_backup_* metrics
	var lastRunTS float64
	if lr := all[settingBackupLastRun]; lr != "" {
		if t, err := time.Parse(time.RFC3339, lr); err == nil {
			lastRunTS = float64(t.Unix())
		}
	}
	lastSuccess := -1.0 // -1 = never run
	if s := all[settingBackupLastSuccess]; s == "true" {
		lastSuccess = 1
	} else if s == "false" {
		lastSuccess = 0
	}

	var backupFileCount int
	if entries, err := os.ReadDir(backupsDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && isBackupFile(e.Name()) {
				backupFileCount++
			}
		}
	}

	fmt.Fprintf(&buf, "\n# HELP warmdesk_backup_last_run_timestamp_seconds Unix timestamp of the last backup attempt (0 if never)\n")
	fmt.Fprintf(&buf, "# TYPE warmdesk_backup_last_run_timestamp_seconds gauge\n")
	fmt.Fprintf(&buf, "warmdesk_backup_last_run_timestamp_seconds %g\n", lastRunTS)

	fmt.Fprintf(&buf, "\n# HELP warmdesk_backup_last_success Last backup result: 1=success 0=failed -1=never run\n")
	fmt.Fprintf(&buf, "# TYPE warmdesk_backup_last_success gauge\n")
	fmt.Fprintf(&buf, "warmdesk_backup_last_success %g\n", lastSuccess)

	fmt.Fprintf(&buf, "\n# HELP warmdesk_backup_files_total Number of backup files currently stored\n")
	fmt.Fprintf(&buf, "# TYPE warmdesk_backup_files_total gauge\n")
	fmt.Fprintf(&buf, "warmdesk_backup_files_total %d\n", backupFileCount)

	// warmdesk_metrics_last_access_* — reflects the previous scrape (updated below)
	var lastAccessTS float64
	if la := all[settingMetricsLastAccess]; la != "" {
		if t, err := time.Parse(time.RFC3339, la); err == nil {
			lastAccessTS = float64(t.Unix())
		}
	}
	lastAccessSuccess := -1.0 // -1 = never accessed
	if s := all[settingMetricsLastSuccess]; s == "true" {
		lastAccessSuccess = 1
	} else if s == "false" {
		lastAccessSuccess = 0
	}

	fmt.Fprintf(&buf, "\n# HELP warmdesk_metrics_last_access_timestamp_seconds Unix timestamp of the previous metrics scrape (0 if never)\n")
	fmt.Fprintf(&buf, "# TYPE warmdesk_metrics_last_access_timestamp_seconds gauge\n")
	fmt.Fprintf(&buf, "warmdesk_metrics_last_access_timestamp_seconds %g\n", lastAccessTS)

	fmt.Fprintf(&buf, "\n# HELP warmdesk_metrics_last_access_success Result of the previous metrics scrape: 1=success 0=failed -1=never\n")
	fmt.Fprintf(&buf, "# TYPE warmdesk_metrics_last_access_success gauge\n")
	fmt.Fprintf(&buf, "warmdesk_metrics_last_access_success %g\n", lastAccessSuccess)

	if dbErr != nil {
		log.Printf("metrics: database error: %v", dbErr)
		saveSetting(settingMetricsLastAccess, time.Now().UTC().Format(time.RFC3339))
		saveSetting(settingMetricsLastSuccess, "false")
		c.String(http.StatusServiceUnavailable, "database error\n")
		return
	}

	c.Header("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	c.String(http.StatusOK, buf.String())

	// Record this successful scrape (next scrape will see it in the metrics above)
	saveSetting(settingMetricsLastAccess, time.Now().UTC().Format(time.RFC3339))
	saveSetting(settingMetricsLastSuccess, "true")
}

func firstErr(prev, err error) error {
	if prev != nil {
		return prev
	}
	return err
}
