package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/models"
)

// Deciding on an approval round records the decision, its history and the
// settled round together; a round that is already settled is not settled
// (or announced) a second time.
func TestRecordApprovalDecisionSettlesOnce(t *testing.T) {
	withTestDB(t)
	approver := models.User{Username: "approver", Email: "a@example.com", PasswordHash: "x", GlobalRole: "user"}
	require.NoError(t, database.DB.Create(&approver).Error)
	grp := models.UserGroup{Name: "CAB"}
	require.NoError(t, database.DB.Create(&grp).Error)
	require.NoError(t, database.DB.Create(&models.GroupMember{GroupID: grp.ID, UserID: approver.ID}).Error)

	ticket := models.Ticket{Title: "Change", Type: "change_request", ChangeStatus: "awaiting_approval"}
	require.NoError(t, database.DB.Create(&ticket).Error)
	updates := StartApprovalRound(&ticket, grp.ID, 1)
	require.NoError(t, database.DB.Model(&ticket).Updates(updates).Error)

	stale := ticket // a second request that read the ticket before the first settled it
	status, err := RecordApprovalDecision(&ticket, approver.ID, "user", ApprovalApproved, "")
	require.NoError(t, err)
	assert.Equal(t, ApprovalApproved, status)
	assert.Equal(t, "approved", ticket.ChangeStatus)

	var stored models.Ticket
	require.NoError(t, database.DB.First(&stored, ticket.ID).Error)
	assert.Equal(t, ApprovalApproved, stored.ApprovalStatus)
	assert.Equal(t, "approved", stored.ChangeStatus)

	status, err = RecordApprovalDecision(&stale, approver.ID, "user", ApprovalApproved, "again")
	require.NoError(t, err)
	assert.Equal(t, ApprovalApproved, status, "the stale request reports the settled status")

	var rounds int64
	database.DB.Model(&models.TicketHistory{}).Where("ticket_id = ? AND event_type = ?", ticket.ID, "approval_round_approved").Count(&rounds)
	assert.Equal(t, int64(1), rounds, "the round is settled exactly once")
}

// SaveTicketStatus writes extra columns with the status change, and also
// when the status stays the same (marking a closed ticket as spam).
func TestSaveTicketStatusAlso(t *testing.T) {
	withTestDB(t)
	ticket := models.Ticket{Title: "Spam", Status: "open"}
	require.NoError(t, database.DB.Create(&ticket).Error)

	require.NoError(t, SaveTicketStatus(&ticket, "closed", 1, TransitionOptions{Also: map[string]any{"is_spam": true}}))
	var got models.Ticket
	require.NoError(t, database.DB.First(&got, ticket.ID).Error)
	assert.Equal(t, "closed", got.Status)
	assert.True(t, got.IsSpam)
	var hist int64
	database.DB.Model(&models.TicketHistory{}).Where("ticket_id = ? AND event_type = ?", ticket.ID, "status_changed").Count(&hist)
	assert.Equal(t, int64(1), hist)

	require.NoError(t, SaveTicketStatus(&ticket, "closed", 1, TransitionOptions{Also: map[string]any{"is_spam": false}}))
	require.NoError(t, database.DB.First(&got, ticket.ID).Error)
	assert.False(t, got.IsSpam, "extra columns are written when the status does not change")
}
