package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/models"
)

func TestSenderMayReplyToTicket(t *testing.T) {
	withTestDB(t)

	cust := models.Customer{Name: "Acme"}
	require.NoError(t, database.DB.Create(&cust).Error)
	other := models.Customer{Name: "Other"}
	require.NoError(t, database.DB.Create(&other).Error)
	require.NoError(t, database.DB.Create(&models.CustomerContact{CustomerID: cust.ID, Name: "Contact", Email: "Contact@Acme.example"}).Error)

	mkUser := func(name, role string, helpdesk bool) models.User {
		u := models.User{Username: name, Email: name + "@example.com", PasswordHash: "x", GlobalRole: role, HelpdeskEnabled: helpdesk}
		require.NoError(t, database.DB.Create(&u).Error)
		return u
	}
	admin := mkUser("admin", "admin", false)
	agent := mkUser("agent", "user", true)
	groupAgent := mkUser("groupagent", "user", true)
	stranger := mkUser("stranger", "user", true)
	inactive := mkUser("inactive", "user", true)
	require.NoError(t, database.DB.Model(&inactive).Update("is_active", false).Error)
	_ = admin

	require.NoError(t, database.DB.Create(&models.CustomerAccess{UserID: agent.ID, CustomerID: cust.ID}).Error)
	require.NoError(t, database.DB.Create(&models.CustomerAccess{UserID: inactive.ID, CustomerID: cust.ID}).Error)
	require.NoError(t, database.DB.Create(&models.CustomerAccess{UserID: stranger.ID, CustomerID: other.ID}).Error)
	grp := models.UserGroup{Name: "Support"}
	require.NoError(t, database.DB.Create(&grp).Error)
	require.NoError(t, database.DB.Create(&models.GroupMember{GroupID: grp.ID, UserID: groupAgent.ID}).Error)
	require.NoError(t, database.DB.Create(&models.GroupCustomerAccess{GroupID: grp.ID, CustomerID: cust.ID, Role: "member"}).Error)

	requester := "requester@client.example"
	ticket := &models.Ticket{CustomerID: &cust.ID, FromEmail: &requester}
	inbox := &models.Ticket{FromEmail: &requester}

	cases := []struct {
		name   string
		ticket *models.Ticket
		from   string
		want   bool
	}{
		{"original sender, other case", ticket, "Requester@Client.example", true},
		{"customer contact", ticket, "contact@acme.example", true},
		{"admin", ticket, "admin@example.com", true},
		{"agent with direct access", ticket, "agent@example.com", true},
		{"agent with group access", ticket, "groupagent@example.com", true},
		{"user without access to this customer", ticket, "stranger@example.com", false},
		{"inactive user", ticket, "inactive@example.com", false},
		{"unknown address", ticket, "attacker@evil.example", false},
		{"empty sender", ticket, "", false},
		{"inbox ticket, helpdesk agent", inbox, "stranger@example.com", true},
		{"inbox ticket, unknown address", inbox, "attacker@evil.example", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, senderMayReplyToTicket(tc.ticket, tc.from))
		})
	}
}
