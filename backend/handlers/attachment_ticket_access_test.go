package handlers

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/models"
	"github.com/tonk/warmdesk/testutil"
)

func TestTicketAttachmentAccess(t *testing.T) {
	db, cleanup := testutil.SetupTestDB()
	prev := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = prev; cleanup() })

	cust := models.Customer{Name: "Acme"}
	require.NoError(t, db.Create(&cust).Error)

	mkUser := func(name, role string, helpdesk bool) uint {
		u := models.User{Username: name, Email: name + "@example.com", PasswordHash: "x", GlobalRole: role, HelpdeskEnabled: helpdesk}
		require.NoError(t, db.Create(&u).Error)
		return u.ID
	}
	agent := mkUser("agent", "user", true)
	noHelpdesk := mkUser("nohelpdesk", "user", false)
	outsider := mkUser("outsider", "user", true)
	customer := mkUser("customer", "customer", false)
	for _, id := range []uint{agent, noHelpdesk, customer} {
		require.NoError(t, db.Create(&models.CustomerAccess{UserID: id, CustomerID: cust.ID}).Error)
	}

	mkTicket := func(customerID *uint, typ string) uint {
		tk := models.Ticket{CustomerID: customerID, Title: "t", Type: typ, Status: "open"}
		require.NoError(t, db.Create(&tk).Error)
		return tk.ID
	}
	normal := mkTicket(&cust.ID, "incident")
	inbox := mkTicket(nil, "incident")
	problem := mkTicket(&cust.ID, "problem")

	mkMsg := func(ticketID uint, private bool) uint {
		m := models.TicketMessage{TicketID: ticketID, UserID: agent, Body: "b", IsPrivate: private}
		require.NoError(t, db.Create(&m).Error)
		return m.ID
	}
	publicMsg := mkMsg(normal, false)
	privateMsg := mkMsg(normal, true)

	ticketAtt := func(id uint) models.Attachment { return models.Attachment{OwnerType: "ticket", OwnerID: id} }
	msgAtt := func(id uint) models.Attachment { return models.Attachment{OwnerType: "ticket_message", OwnerID: id} }

	cases := []struct {
		name  string
		att   models.Attachment
		user  uint
		role  string
		allow bool
	}{
		{"agent, customer ticket", ticketAtt(normal), agent, "user", true},
		{"agent, private note", msgAtt(privateMsg), agent, "user", true},
		{"agent, inbox ticket", ticketAtt(inbox), agent, "user", true},
		{"no helpdesk flag, customer ticket", ticketAtt(normal), noHelpdesk, "user", false},
		{"no helpdesk flag, inbox ticket", ticketAtt(inbox), noHelpdesk, "user", false},
		{"agent without customer access", ticketAtt(normal), outsider, "user", false},
		{"customer, own ticket", ticketAtt(normal), customer, "customer", true},
		{"customer, public message", msgAtt(publicMsg), customer, "customer", true},
		{"customer, private note", msgAtt(privateMsg), customer, "customer", false},
		{"customer, problem ticket", ticketAtt(problem), customer, "customer", false},
		{"customer, inbox ticket", ticketAtt(inbox), customer, "customer", false},
		{"missing ticket", ticketAtt(9999), agent, "user", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkAttachmentAccess(tc.att, tc.user, tc.role)
			if tc.allow {
				assert.NoError(t, err)
			} else {
				assert.Error(t, err)
			}
		})
	}
}
