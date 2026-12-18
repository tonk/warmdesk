package services

import (
	"bytes"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"

	imap "github.com/emersion/go-imap"
	"github.com/emersion/go-imap/client"
	sasl "github.com/emersion/go-sasl"
	"github.com/tonk/warmdesk/config"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/models"
	appws "github.com/tonk/warmdesk/ws"
)

var imapConfigReader func() config.IMAPConfig

// imapOAuth2TokenRefresher is called before each poll to refresh the OAuth2
// access token if it has expired. Returns true if the token was refreshed.
var imapOAuth2TokenRefresher func() bool

// SetIMAPOAuth2TokenRefresher registers a callback that refreshes the IMAP
// OAuth2 access token when it expires.
func SetIMAPOAuth2TokenRefresher(fn func() bool) {
	imapOAuth2TokenRefresher = fn
}

// SetIMAPConfigReader registers a callback that returns live IMAP settings from
// the database. Call this from main.go after the database is initialised.
func SetIMAPConfigReader(fn func() config.IMAPConfig) {
	imapConfigReader = fn
}

// IMAPService polls an IMAP mailbox and creates helpdesk tickets from new mail.
type IMAPService struct{}

// NewIMAPService creates an IMAPService. Call StartPolling in a goroutine.
func NewIMAPService() *IMAPService {
	return &IMAPService{}
}

func (s *IMAPService) cfg() config.IMAPConfig {
	if imapConfigReader != nil {
		return imapConfigReader()
	}
	return config.IMAPConfig{}
}

// StartPolling loops forever, polling the configured mailbox at the configured
// interval. It exits when stop is closed.
func (s *IMAPService) StartPolling(stop <-chan struct{}) {
	log.Println("imap: polling service started")
	for {
		cfg := s.cfg()
		interval := time.Duration(cfg.PollInterval) * time.Second
		if interval < 30*time.Second {
			interval = 30 * time.Second
		}

		if cfg.Enabled && cfg.Host != "" {
			if n, err := s.poll(cfg); err != nil {
				log.Printf("imap: poll error: %v", err)
			} else if n > 0 {
				log.Printf("imap: poll complete — %d message(s) processed", n)
			}
		}

		select {
		case <-stop:
			log.Println("imap: polling service stopped")
			return
		case <-time.After(interval):
		}
	}
}

// connectAndLogin dials the IMAP server and authenticates. It supports two
// authentication mechanisms:
//   - "oauth2": uses SASL XOAUTH2 or OAUTHBEARER with the configured access token
//   - "plain" (default): password-based LOGIN, with STARTTLS fallback when the
//     server advertises LOGINDISABLED
func (s *IMAPService) connectAndLogin(cfg config.IMAPConfig) (*client.Client, error) {
	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)

	var c *client.Client
	var err error
	if cfg.UseTLS {
		c, err = client.DialTLS(addr, &tls.Config{ServerName: cfg.Host})
	} else {
		c, err = client.Dial(addr)
	}
	if err != nil {
		return nil, fmt.Errorf("connect %s: %w", addr, err)
	}

	if cfg.AuthMechanism == "oauth2" {
		if cfg.AccessToken == "" {
			c.Logout() //nolint:errcheck
			return nil, fmt.Errorf("login: OAuth2 access token is empty")
		}
		// Try XOAUTH2 first, fall back to OAUTHBEARER
		xo2 := &xoauth2Client{username: cfg.Username, token: cfg.AccessToken}
		if err := c.Authenticate(xo2); err != nil {
			// Try OAUTHBEARER as fallback
			ob := sasl.NewOAuthBearerClient(&sasl.OAuthBearerOptions{
				Username: cfg.Username,
				Token:    cfg.AccessToken,
			})
			if authErr := c.Authenticate(ob); authErr != nil {
				c.Logout() //nolint:errcheck
				return nil, fmt.Errorf("login (oauth2): %w (xoauth2: %v)", authErr, err)
			}
		}
	} else {
		if err := c.Login(cfg.Username, cfg.Password); err != nil {
			if !cfg.UseTLS && errors.Is(err, client.ErrLoginDisabled) {
				if ok, _ := c.SupportStartTLS(); ok {
					if tlsErr := c.StartTLS(&tls.Config{ServerName: cfg.Host}); tlsErr == nil {
						if loginErr := c.Login(cfg.Username, cfg.Password); loginErr == nil {
							return c, nil
						}
					}
				}
			}
			c.Logout() //nolint:errcheck
			return nil, fmt.Errorf("login: %w", err)
		}
	}

	return c, nil
}

func (s *IMAPService) poll(cfg config.IMAPConfig) (int, error) {
	// Refresh OAuth2 token if needed before connecting
	if imapOAuth2TokenRefresher != nil && cfg.AuthMechanism == "oauth2" {
		imapOAuth2TokenRefresher()
	}
	c, err := s.connectAndLogin(cfg)
	if err != nil {
		return 0, err
	}
	defer c.Logout() //nolint:errcheck

	mailbox := strings.TrimSpace(cfg.Mailbox)
	if mailbox == "" {
		mailbox = "INBOX"
	}
	if _, err := c.Select(mailbox, false); err != nil {
		return 0, fmt.Errorf("select %q: %w", mailbox, err)
	}

	criteria := imap.NewSearchCriteria()
	// Search all messages — processMessage deduplicates by Message-ID, so
	// messages that were already imported or delivered with \Seen set are
	// handled correctly.
	seqNums, err := c.Search(criteria)
	if err != nil {
		return 0, fmt.Errorf("search: %w", err)
	}
	if len(seqNums) == 0 {
		return 0, nil
	}

	log.Printf("imap: found %d message(s) to process", len(seqNums))

	seqSet := new(imap.SeqSet)
	seqSet.AddNum(seqNums...)

	section := &imap.BodySectionName{}
	items := []imap.FetchItem{section.FetchItem(), imap.FetchEnvelope, imap.FetchUid}
	messages := make(chan *imap.Message, 10)
	fetchErr := make(chan error, 1)
	go func() {
		fetchErr <- c.Fetch(seqSet, items, messages)
	}()

	var processed []uint32
	for msg := range messages {
		if err := s.processMessage(msg, section); err != nil {
			log.Printf("imap: process msg %d: %v", msg.SeqNum, err)
		} else {
			processed = append(processed, msg.Uid)
		}
	}
	if err := <-fetchErr; err != nil {
		return len(processed), fmt.Errorf("fetch: %w", err)
	}

	if len(processed) > 0 {
		moveSet := new(imap.SeqSet)
		moveSet.AddNum(processed...)

		dest := strings.TrimSpace(cfg.ProcessedMailbox)
		if dest == "" {
			dest = "Processed"
		}

		// Try to create the destination mailbox (harmless if it already exists)
		if err := c.Create(dest); err != nil {
			log.Printf("imap: create %q (may already exist): %v", dest, err)
		}

		// After Create the client is in AuthenticatedState — re-select source
		if _, err := c.Select(mailbox, false); err != nil {
			log.Printf("imap: re-select %q: %v", mailbox, err)
		} else if err := c.UidMove(moveSet, dest); err != nil {
			log.Printf("imap: move to %q: %v (falling back to mark seen)", dest, err)
			markSet := new(imap.SeqSet)
			markSet.AddNum(processed...)
			item := imap.FormatFlagsOp(imap.AddFlags, true)
			flags := []interface{}{imap.SeenFlag}
			if err2 := c.Store(markSet, item, flags, nil); err2 != nil {
				log.Printf("imap: mark seen: %v", err2)
			}
		}
	}
	log.Printf("imap: processed %d message(s)", len(processed))
	return len(processed), nil
}

func (s *IMAPService) processMessage(msg *imap.Message, section *imap.BodySectionName) error {
	r := msg.GetBody(section)
	if r == nil {
		return fmt.Errorf("empty body")
	}

	rawBytes, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("read body: %w", err)
	}
	rawStr := string(rawBytes)

	m, err := mail.ReadMessage(bytes.NewReader(rawBytes))
	if err != nil {
		return fmt.Errorf("parse: %w", err)
	}

	// Deduplication by Message-ID
	msgID := strings.TrimSpace(m.Header.Get("Message-Id"))
	if msgID != "" {
		var count int64
		database.DB.Model(&models.Ticket{}).Where("email_message_id = ?", msgID).Count(&count)
		if count > 0 {
			return nil // already imported
		}
	}

	fromEmail := ""
	fromName := ""
	if fromAddr, err := mail.ParseAddress(m.Header.Get("From")); err == nil && fromAddr != nil {
		fromEmail = fromAddr.Address
		fromName = fromAddr.Name
	}

	// attachReply adds the mail as a message on an existing ticket, but only
	// when the sender may reply to that ticket (see senderMayReplyToTicket).
	// Ticket IDs are sequential and Message-IDs travel in mail headers, so
	// without this check anyone able to mail the support address could write
	// into (and reopen) any ticket. A refused reply falls through to a new
	// ticket, so the mail is never lost.
	//
	// A database error is returned, so poll() leaves the mail in the source
	// mailbox and retries it instead of moving a lost reply to Processed; the
	// ticket is only reopened once the message is stored.
	attachReply := func(parent *models.Ticket, via string) (bool, error) {
		if !senderMayReplyToTicket(parent, fromEmail) {
			log.Printf("imap: sender %q may not reply to ticket #%d (%s); creating a new ticket instead", fromEmail, parent.ID, via)
			return false, nil
		}
		body, _ := extractPlainText(m)
		if body == "" {
			body = "(no body)"
		}
		body = stripQuotedReplies(body)
		if err := database.DB.Create(&models.TicketMessage{
			TicketID: parent.ID,
			UserID:   systemUserID(),
			Body:     body,
			FromName: fromName,
			Inbound:  true,
		}).Error; err != nil {
			return false, fmt.Errorf("add reply to ticket #%d: %w", parent.ID, err)
		}
		reopenOnRequesterReply(parent)
		broadcastTicketEvent(appws.TypeTicketMsgAdded, parent.ID)
		log.Printf("imap: reply added to ticket #%d via %s", parent.ID, via)
		return true, nil
	}

	// Custom header check: if the incoming email carries X-WarmDesk-Ticket-Id,
	// route it directly to that ticket without relying on Subject or In-Reply-To.
	if xid := m.Header.Get("X-WarmDesk-Ticket-Id"); xid != "" {
		xid = strings.TrimSpace(xid)
		if parsed, err := strconv.ParseUint(xid, 10, 64); err == nil {
			var parent models.Ticket
			if err := database.DB.First(&parent, uint(parsed)).Error; err == nil {
				if ok, err := attachReply(&parent, "X-WarmDesk-Ticket-Id header"); ok || err != nil {
					return err
				}
			}
		}
	}

	subject, _ := decodeRFC2047(m.Header.Get("Subject"))
	subject = strings.TrimSpace(subject)
	if subject == "" {
		subject = "(no subject)"
	}

	inReplyTo := strings.TrimSpace(m.Header.Get("In-Reply-To"))

	body, err := extractPlainText(m)
	if err != nil || body == "" {
		body = subject
	}
	body = stripQuotedReplies(body)

	// customer= directive: customer=Acme or customer=42
	customerID := parseCustomerDirective(body)

	systemUserID := systemUserID()

	// Parse References header for fallback threading
	references := strings.Fields(m.Header.Get("References"))

	// findParentTicket tries to locate an existing ticket by a message ID value.
	findParentTicket := func(msgIDVal string) *models.Ticket {
		var parent models.Ticket
		if err := database.DB.Where("email_message_id = ?", msgIDVal).First(&parent).Error; err != nil {
			return nil
		}
		return &parent
	}

	// extractTicketID extracts a ticket ID from a "[#N]" pattern in the subject.
	extractTicketID := func(subject string) uint {
		re := regexp.MustCompile(`\[#(\d+)\]`)
		matches := re.FindStringSubmatch(subject)
		if len(matches) < 2 {
			return 0
		}
		id, err := strconv.ParseUint(matches[1], 10, 64)
		if err != nil {
			return 0
		}
		return uint(id)
	}

	// Reply threading: check In-Reply-To first, then fall back to References.
	var parent *models.Ticket
	if inReplyTo != "" {
		parent = findParentTicket(inReplyTo)
	}
	if parent == nil {
		for _, ref := range references {
			ref = strings.Trim(ref, "<>")
			if ref == "" {
				continue
			}
			parent = findParentTicket(ref)
			if parent != nil {
				break
			}
		}
	}
	if parent != nil {
		if ok, err := attachReply(parent, "In-Reply-To/References"); ok || err != nil {
			return err
		}
	}

	// Subject-based fallback: look for [#N] in subject to match an existing ticket.
	if id := extractTicketID(subject); id > 0 {
		var byID models.Ticket
		if err := database.DB.First(&byID, id).Error; err == nil {
			if ok, err := attachReply(&byID, "subject ["+subject+"]"); ok || err != nil {
				return err
			}
		}
	}

	// New ticket
	var msgIDPtr *string
	if msgID != "" {
		msgIDPtr = &msgID
	}
	var fromEmailPtr *string
	if fromEmail != "" {
		fromEmailPtr = &fromEmail
	}
	var fromNamePtr *string
	if fromName != "" {
		fromNamePtr = &fromName
	}
	var rawEmailPtr *string
	if rawStr != "" {
		rawEmailPtr = &rawStr
	}
	ticket := models.Ticket{
		CustomerID:     customerID,
		Title:          subject,
		Description:    body,
		Type:           "service_request",
		Status:         "new",
		Priority:       "medium",
		CreatedByID:    systemUserID,
		EmailMessageID: msgIDPtr,
		FromEmail:      fromEmailPtr,
		FromName:       fromNamePtr,
		RawEmail:       rawEmailPtr,
	}
	ApplySla(&ticket)
	if err := database.DB.Create(&ticket).Error; err != nil {
		return fmt.Errorf("create ticket: %w", err)
	}
	broadcastTicketEvent(appws.TypeTicketCreated, ticket.ID)
	log.Printf("imap: created ticket #%d %q", ticket.ID, subject)
	return nil
}

// defaultService holds the running IMAPService so handlers can trigger polls.
var defaultService *IMAPService

func SetDefaultService(s *IMAPService) { defaultService = s }
func GetDefaultService() *IMAPService  { return defaultService }

// TestIMAPConnection tests a connection without requiring a running IMAPService.
func TestIMAPConnection(cfg config.IMAPConfig) error {
	return (&IMAPService{}).TestConnection(cfg)
}

// PollOnce runs a single poll cycle using the current live config.
// Returns the number of messages processed.
func (s *IMAPService) PollOnce() (int, error) {
	cfg := s.cfg()
	if !cfg.Enabled || cfg.Host == "" {
		return 0, fmt.Errorf("IMAP not configured or disabled")
	}
	return s.poll(cfg)
}

// TestConnection connects, logs in, and verifies the configured mailbox exists
// by selecting it.  This catches "no such mailbox" errors that would otherwise
// only surface during polling.
func (s *IMAPService) TestConnection(cfg config.IMAPConfig) error {
	if cfg.Host == "" {
		return fmt.Errorf("host is required")
	}
	c, err := s.connectAndLogin(cfg)
	if err != nil {
		return err
	}
	defer c.Logout() //nolint:errcheck

	mailbox := strings.TrimSpace(cfg.Mailbox)
	if mailbox == "" {
		mailbox = "INBOX"
	}
	if _, err := c.Select(mailbox, false); err != nil {
		return fmt.Errorf("select %q: %w", mailbox, err)
	}
	return nil
}

// systemUserID returns the ID of the first admin user, or 1 as fallback.
func systemUserID() uint { return SystemUserID() }

// senderMayReplyToTicket reports whether a mail from fromEmail may be added
// to ticket t as a reply. Allowed are: the ticket's original sender, a contact
// of the ticket's customer, a global admin, and an active user with access to
// the ticket's customer (direct or via a group) — or, for a ticket without a
// customer, an active helpdesk agent. The From header itself is not
// authenticated, but this at least requires knowing who is involved in the
// ticket instead of just guessing a sequential ticket number.
func senderMayReplyToTicket(t *models.Ticket, fromEmail string) bool {
	from := strings.ToLower(strings.TrimSpace(fromEmail))
	if t == nil || from == "" {
		return false
	}
	if t.FromEmail != nil && strings.ToLower(strings.TrimSpace(*t.FromEmail)) == from {
		return true
	}
	if t.CustomerID != nil {
		var contacts int64
		database.DB.Model(&models.CustomerContact{}).
			Where("customer_id = ? AND LOWER(email) = ?", *t.CustomerID, from).
			Count(&contacts)
		if contacts > 0 {
			return true
		}
	}

	var u models.User
	if err := database.DB.Where("LOWER(email) = ? AND is_active = ?", from, true).First(&u).Error; err != nil {
		return false
	}
	if u.GlobalRole == "admin" {
		return true
	}
	if t.CustomerID == nil {
		return u.HelpdeskEnabled && u.GlobalRole != "customer"
	}
	var direct int64
	database.DB.Model(&models.CustomerAccess{}).
		Where("user_id = ? AND customer_id = ?", u.ID, *t.CustomerID).
		Count(&direct)
	if direct > 0 {
		return true
	}
	var viaGroup int64
	database.DB.Raw(`
		SELECT COUNT(*) FROM group_customer_accesses gca
		JOIN group_members gm ON gm.group_id = gca.group_id
		WHERE gm.user_id = ? AND gca.customer_id = ?`, u.ID, *t.CustomerID).Scan(&viaGroup)
	return viaGroup > 0
}

// reopenOnRequesterReply moves a ticket back to "open" when the requester
// replies by email: a resolved/closed ticket is reopened (and counted as a
// reopen), a pending one resumes its SLA clock.
func reopenOnRequesterReply(t *models.Ticket) {
	if t.Status != "pending" && !IsResolvedStatus(t.Status) {
		return
	}
	log.Printf("imap: reopening ticket #%d (was %s) on customer reply", t.ID, t.Status)
	SaveTicketStatus(t, "open", SystemUserID(), TransitionOptions{CountReopen: true})
}

// decodeRFC2047 decodes an RFC 2047 encoded header value (e.g. =?UTF-8?B?...?=).
func decodeRFC2047(s string) (string, error) {
	dec := new(mime.WordDecoder)
	return dec.DecodeHeader(s)
}

// extractPlainText walks a MIME message and returns the first text/plain part.
func extractPlainText(m *mail.Message) (string, error) {
	return extractPlainTextFromHeader(m.Header, m.Body)
}

func extractPlainTextFromHeader(h mail.Header, body io.Reader) (string, error) {
	ct := h.Get("Content-Type")
	if ct == "" {
		ct = "text/plain"
	}
	mediaType, params, err := mime.ParseMediaType(ct)
	if err != nil {
		b, err2 := io.ReadAll(body)
		return strings.TrimSpace(string(b)), err2
	}

	if strings.HasPrefix(mediaType, "multipart/") {
		mr := multipart.NewReader(body, params["boundary"])
		for {
			part, err := mr.NextPart()
			if err != nil {
				break
			}
			partCT := part.Header.Get("Content-Type")
			partMedia, _, _ := mime.ParseMediaType(partCT)
			if strings.HasPrefix(partMedia, "multipart/") {
				text, err := extractPlainTextFromHeader(mail.Header(part.Header), part)
				if err == nil && text != "" {
					return text, nil
				}
				continue
			}
			if strings.EqualFold(partMedia, "text/plain") {
				return readPartBody(part, part.Header.Get("Content-Transfer-Encoding"))
			}
		}
		return "", fmt.Errorf("no text/plain part found")
	}

	return readPartBody(body, h.Get("Content-Transfer-Encoding"))
}

func readPartBody(r io.Reader, encoding string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "quoted-printable":
		b, err := io.ReadAll(quotedprintable.NewReader(r))
		return strings.TrimSpace(string(b)), err
	default:
		b, err := io.ReadAll(r)
		return strings.TrimSpace(string(b)), err
	}
}

var (
	reQuotedLine = regexp.MustCompile(`(?m)^>.*$`)
	reOnWrote    = regexp.MustCompile(`(?m)^On .{0,200}wrote:.*$`)
	reTrailingNL = regexp.MustCompile(`\n{3,}`)
	reCustomer   = regexp.MustCompile(`(?i)customer\s*=\s*(\S+)`)
)

// stripQuotedReplies removes quoted reply blocks from an email body.
func stripQuotedReplies(s string) string {
	s = reOnWrote.ReplaceAllString(s, "")
	s = reQuotedLine.ReplaceAllString(s, "")
	s = reTrailingNL.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

// broadcastTicketEvent sends a WebSocket notification to all connected users.
func broadcastTicketEvent(eventType string, ticketID uint) {
	msg := appws.Message{
		Type:    eventType,
		Payload: map[string]any{"ticket_id": ticketID},
	}
	for _, u := range appws.GetAllOnlineUsers() {
		appws.BroadcastToUser(u.ID, msg)
	}
}

// parseCustomerDirective looks for "customer=<name or id>" in the body.
// Returns the customer ID if found, or nil.
func parseCustomerDirective(body string) *uint {
	m := reCustomer.FindStringSubmatch(body)
	if m == nil {
		return nil
	}
	value := strings.TrimSpace(m[1])
	if value == "" {
		return nil
	}
	// Try numeric ID first
	var id uint
	if _, err := fmt.Sscanf(value, "%d", &id); err == nil && id > 0 {
		var c models.Customer
		if database.DB.First(&c, id).Error == nil {
			return &c.ID
		}
	}
	// Try by name (case-insensitive)
	var c models.Customer
	if database.DB.Where("lower(name) = lower(?)", value).First(&c).Error == nil {
		return &c.ID
	}
	return nil
}
