package services

import (
	"bytes"
	"strings"
	"testing"

	"github.com/emersion/go-imap"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/models"
)

func imapTestMessage(raw string) (*imap.Message, *imap.BodySectionName) {
	section := &imap.BodySectionName{}
	msg := imap.NewMessage(1, []imap.FetchItem{section.FetchItem()})
	msg.Body[section] = bytes.NewBufferString(strings.ReplaceAll(raw, "\n", "\r\n"))
	return msg, section
}

// A mail is handled once, also when it stays in the mailbox (no MOVE): a
// mail without Message-ID does not become a new ticket on every poll, and a
// reply is not added to its ticket again.
func TestIMAPProcessMessageDedup(t *testing.T) {
	withTestDB(t)
	s := &IMAPService{}
	count := func(model any) int64 {
		var n int64
		require.NoError(t, database.DB.Model(model).Count(&n).Error)
		return n
	}

	noID := "From: Alice <alice@client.example>\nSubject: Printer broken\n\nIt is broken.\n"
	for i := 0; i < 3; i++ {
		msg, sec := imapTestMessage(noID)
		require.NoError(t, s.processMessage(msg, sec))
	}
	assert.Equal(t, int64(1), count(&models.Ticket{}), "a mail without Message-ID is imported once")

	withID := "From: Bob <bob@client.example>\nMessage-Id: <first@client.example>\nSubject: VPN\n\nVPN down.\n"
	for i := 0; i < 2; i++ {
		msg, sec := imapTestMessage(withID)
		require.NoError(t, s.processMessage(msg, sec))
	}
	assert.Equal(t, int64(2), count(&models.Ticket{}))

	var ticket models.Ticket
	require.NoError(t, database.DB.Where("title = ?", "VPN").First(&ticket).Error)
	reply := "From: Bob <bob@client.example>\nMessage-Id: <reply@client.example>\nIn-Reply-To: <first@client.example>\nSubject: Re: VPN\n\nStill down.\n"
	for i := 0; i < 3; i++ {
		msg, sec := imapTestMessage(reply)
		require.NoError(t, s.processMessage(msg, sec))
	}
	var msgs int64
	require.NoError(t, database.DB.Model(&models.TicketMessage{}).Where("ticket_id = ?", ticket.ID).Count(&msgs).Error)
	assert.Equal(t, int64(1), msgs, "a reply that stays in the mailbox is added once")

	assert.True(t, imapAlreadyProcessed(imapMessageIDKey("reply@client.example"), "reply@client.example"),
		"the envelope pre-check recognises the Message-ID with or without <>")
}

// Mails imported before the processed-message record existed are recognised
// by the Message-ID stored on their ticket.
func TestIMAPAlreadyProcessedLegacyTicket(t *testing.T) {
	withTestDB(t)
	id := "<legacy@client.example>"
	require.NoError(t, database.DB.Create(&models.Ticket{Title: "Old", EmailMessageID: &id}).Error)
	assert.True(t, imapAlreadyProcessed(imapMessageIDKey(id), id))
	assert.True(t, imapAlreadyProcessed(imapMessageIDKey("legacy@client.example"), "legacy@client.example"))
	assert.False(t, imapAlreadyProcessed(imapMessageIDKey("<new@client.example>"), "<new@client.example>"))
}
