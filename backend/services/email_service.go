package services

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"html"
	"net/mail"
	"net/smtp"
	"regexp"
	"strings"

	"crypto/tls"
	"errors"
	"github.com/tonk/warmdesk/config"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/models"
	appws "github.com/tonk/warmdesk/ws"
	"net"
	"time"
)

// RFC 5322 §2.1.1: each line must not exceed 998 characters.
// We fold at 990 to leave room for the \r\n continuation.
const maxSMTPLineLen = 990

// foldBody splits long lines at word boundaries to comply with SMTP line-length
// limits.  Each line longer than maxSMTPLineLen is folded with \r\n continuation.
func foldBody(body string) string {
	lines := strings.Split(body, "\n")
	var b strings.Builder
	for i, line := range lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(foldLine(line))
	}
	return b.String()
}

func foldLine(line string) string {
	if len(line) <= maxSMTPLineLen {
		return line
	}
	var b strings.Builder
	rest := line
	for len(rest) > maxSMTPLineLen {
		cut := maxSMTPLineLen
		if idx := strings.LastIndex(rest[:maxSMTPLineLen], " "); idx > 0 {
			cut = idx
		}
		b.WriteString(rest[:cut])
		b.WriteString("\r\n")
		rest = rest[cut:]
		rest = strings.TrimLeft(rest, " ")
	}
	b.WriteString(rest)
	return b.String()
}

// envelopeAddress extracts the bare email address from a From value that may
// be either a plain address ("a@b.com") or RFC 5322 display-name form
// ("Display Name <a@b.com>").  smtp.SendMail requires the bare address for
// the SMTP envelope; the full string is used unchanged in the From: header.
func envelopeAddress(from string) string {
	if addr, err := mail.ParseAddress(from); err == nil {
		return addr.Address
	}
	return from
}

// smtpConfigReader is set by main to avoid an import cycle
// (services → handlers is not allowed; handlers → services is fine).
var smtpConfigReader func() config.SMTPConfig

// SetSMTPConfigReader registers the function used to read live SMTP settings.
func SetSMTPConfigReader(fn func() config.SMTPConfig) {
	smtpConfigReader = fn
}

// globalEmailService is the EmailService instance created in main.go, stored
// here so handlers can send emails without holding a direct reference.
var globalEmailService *EmailService

// SetEmailService stores the global EmailService created at startup.
func SetEmailService(s *EmailService) { globalEmailService = s }

// GetEmailService returns the global EmailService (nil if not yet initialised).
func GetEmailService() *EmailService { return globalEmailService }

var mentionRe = regexp.MustCompile(`@([a-zA-Z0-9_]+)`)

// EmailService sends SMTP emails, reading configuration dynamically so admin
// changes take effect without a server restart.
type EmailService struct {
	fallback config.SMTPConfig // used when smtpConfigReader is not set
}

// NewEmailService creates an EmailService with a fallback config (from the YAML file).
func NewEmailService(cfg config.SMTPConfig) *EmailService {
	return &EmailService{fallback: cfg}
}

func (s *EmailService) cfg() config.SMTPConfig {
	if smtpConfigReader != nil {
		return smtpConfigReader()
	}
	return s.fallback
}

// sanitizeHeaderValue removes CR, LF and NUL from a header value. Subjects,
// recipients and threading IDs partly come from outside (ticket titles,
// In-Reply-To of incoming mail); a line break in them would let the sender add
// headers of their own, e.g. "Bcc:", to outgoing mail. A line break becomes a
// space, so a multi-line title still reads as one line.
func sanitizeHeaderValue(v string) string {
	v = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\x00", "").Replace(v)
	return strings.TrimSpace(v)
}

// headerLine builds one "Name: value" header with a sanitized, folded value.
func headerLine(name, value string) string {
	return name + ": " + foldHeader(sanitizeHeaderValue(value))
}

// foldHeader folds a header value (e.g. Subject) if it exceeds maxLen, using
// \r\n followed by a space for continuation per RFC 5322 §2.2.3.
func foldHeader(value string) string {
	if len(value) <= maxSMTPLineLen {
		return value
	}
	var b strings.Builder
	rest := value
	for len(rest) > maxSMTPLineLen {
		cut := maxSMTPLineLen
		if idx := strings.LastIndex(rest[:maxSMTPLineLen], " "); idx > 0 {
			cut = idx
		}
		b.WriteString(rest[:cut])
		b.WriteString("\r\n ")
		rest = rest[cut:]
		rest = strings.TrimLeft(rest, " ")
	}
	b.WriteString(rest)
	return b.String()
}

// SendReply sends an email reply to a ticket's original sender with threading
// headers (Message-ID, In-Reply-To, References) so the customer's follow-up
// reply is threaded back to the same ticket by the IMAP polling service.
// The plain-text part carries the reply unchanged (the IMAP poller reads that
// part of the customer's answer); the HTML part wraps it in the branded shell
// so the company logo is shown.
func (s *EmailService) SendReply(to, subject, body string, ticketID uint, inReplyTo, references string) error {
	cfg := s.cfg()
	if cfg.Host == "" {
		return nil
	}
	from := s.from(cfg)

	// Generate a unique Message-ID with the ticket ID embedded for lookup
	randBytes := make([]byte, 8)
	rand.Read(randBytes) //nolint:errcheck
	domain := "warmdesk.local"
	if at := strings.LastIndex(from, "@"); at != -1 {
		if d := strings.TrimRight(from[at+1:], ">"); d != "" {
			domain = d
		}
	}
	msgID := fmt.Sprintf("<warmdesk-%d-%s@%s>", ticketID, hex.EncodeToString(randBytes), domain)

	headers := []string{
		headerLine("From", from),
		headerLine("To", to),
		headerLine("Subject", subject),
		headerLine("Message-ID", msgID),
	}
	inReplyTo = sanitizeHeaderValue(inReplyTo)
	references = sanitizeHeaderValue(references)
	if inReplyTo != "" {
		headers = append(headers, headerLine("In-Reply-To", inReplyTo))
		refs := inReplyTo
		if references != "" && references != inReplyTo {
			refs = references + " " + inReplyTo
		}
		headers = append(headers, headerLine("References", refs))
	}
	headers = append(headers, fmt.Sprintf("X-WarmDesk-Ticket-Id: %d", ticketID))

	return s.deliver(cfg, from, []string{to}, buildMIMEMessage(headers, body, ticketReplyHTML(ticketID, body), nil))
}

// ticketReplyHTML renders a plain-text ticket reply as a branded HTML email.
func ticketReplyHTML(ticketID uint, body string) string {
	escaped := strings.ReplaceAll(html.EscapeString(strings.ReplaceAll(body, "\r\n", "\n")), "\n", "<br>\n")
	content := `<tr><td class="wd-body" style="padding:28px 32px;font-size:15px;color:#333;line-height:1.6">` +
		escaped + `</td></tr>`
	return WrapHTML(fmt.Sprintf("Ticket #%d", ticketID), content)
}

// SendHTML sends a multipart/alternative email with both a plain-text fallback
// and an HTML body. Clients that support HTML will render the HTML version.
// Images embedded as data: URIs (company logo, WarmDesk icon) are sent as
// inline cid: parts.
func (s *EmailService) SendHTML(to, subject, htmlBody, textBody string) error {
	return s.SendHTMLMulti([]string{to}, subject, htmlBody, textBody)
}

// SendHTMLMulti is like SendHTML but delivers a single message to multiple
// recipients at once — used for settings (e.g. backup notifications) that
// may list more than one address.
func (s *EmailService) SendHTMLMulti(to []string, subject, htmlBody, textBody string) error {
	if len(to) == 0 {
		return nil
	}
	cfg := s.cfg()
	if cfg.Host == "" {
		return nil
	}
	from := s.from(cfg)
	headers := []string{
		headerLine("From", from),
		headerLine("To", strings.Join(to, ", ")),
		headerLine("Subject", subject),
	}
	return s.deliver(cfg, from, to, buildMIMEMessage(headers, textBody, htmlBody, nil))
}

// SendWithHTMLAndAttachment sends a multipart/mixed email with an HTML body (and
// plain-text fallback) plus a single binary attachment.
func (s *EmailService) SendWithHTMLAndAttachment(to, subject, plainText, htmlBody, filename, mimeType string, data []byte) error {
	cfg := s.cfg()
	if cfg.Host == "" {
		return nil
	}
	from := s.from(cfg)
	headers := []string{
		headerLine("From", from),
		headerLine("To", to),
		headerLine("Subject", subject),
	}
	att := &mailAttachment{filename: filename, contentType: mimeType, data: data}
	return s.deliver(cfg, from, []string{to}, buildMIMEMessage(headers, plainText, htmlBody, att))
}

func (s *EmailService) from(cfg config.SMTPConfig) string {
	if cfg.From == "" {
		return "warmdesk@localhost"
	}
	return cfg.From
}

// smtpSlots limits concurrent SMTP sessions; notifications are sent from
// goroutines, so a burst would otherwise open a connection per mail.
var smtpSlots = make(chan struct{}, 4)

// smtpTimeout bounds one whole SMTP session. smtp.SendMail has none, so a
// server that stops answering kept every sending goroutine forever.
const smtpTimeout = 60 * time.Second

func (s *EmailService) deliver(cfg config.SMTPConfig, from string, to []string, msg string) error {
	var auth smtp.Auth
	if cfg.Username != "" {
		auth = smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)
	}
	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	smtpSlots <- struct{}{}
	defer func() { <-smtpSlots }()
	return sendMailTimeout(addr, cfg.Host, auth, envelopeAddress(from), to, []byte(msg), smtpTimeout)
}

// sendMailTimeout is smtp.SendMail with a deadline on the connection.
func sendMailTimeout(addr, host string, auth smtp.Auth, from string, to []string, msg []byte, timeout time.Duration) error {
	for _, a := range append([]string{from}, to...) {
		if strings.ContainsAny(a, "\r\n") {
			return errors.New("smtp: address contains CR or LF")
		}
	}
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(timeout))
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if err := c.Hello("localhost"); err != nil {
		return err
	}
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return err
		}
	}
	if auth != nil {
		if ok, _ := c.Extension("AUTH"); !ok {
			return errors.New("smtp: server doesn't support AUTH")
		}
		if err := c.Auth(auth); err != nil {
			return err
		}
	}
	if err := c.Mail(from); err != nil {
		return err
	}
	for _, r := range to {
		if err := c.Rcpt(r); err != nil {
			return err
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// NotificationService sends in-app and email notifications.
type NotificationService struct {
	email *EmailService
}

func NewNotificationService(email *EmailService) *NotificationService {
	return &NotificationService{email: email}
}

// ExtractMentions returns unique usernames found in @username patterns.
func ExtractMentions(body string) []string {
	matches := mentionRe.FindAllStringSubmatch(body, -1)
	seen := map[string]bool{}
	var names []string
	for _, m := range matches {
		if !seen[m[1]] {
			seen[m[1]] = true
			names = append(names, m[1])
		}
	}
	return names
}

// NotifyMentions sends real-time WS notifications to online users and emails to offline users.
func (ns *NotificationService) NotifyMentions(body string, senderID uint, context string) {
	usernames := ExtractMentions(body)
	if len(usernames) == 0 {
		return
	}

	var sender models.User
	database.DB.First(&sender, senderID)
	senderName := sender.DisplayName
	if senderName == "" {
		senderName = sender.Username
	}

	preview := body
	if r := []rune(preview); len(r) > 120 {
		preview = string(r[:120]) + "..."
	}

	var users []models.User
	database.DB.Where("username IN ?", usernames).Find(&users)

	for _, u := range users {
		if u.ID == senderID {
			continue
		}
		if appws.IsUserOnline(u.ID) {
			appws.BroadcastToUser(u.ID, appws.Message{
				Type: appws.TypeMentionNotification,
				Payload: map[string]interface{}{
					"sender_name": senderName,
					"body":        preview,
					"context":     context,
				},
			})
			continue
		}
		if !u.EmailNotifications {
			continue
		}
		subject := "You were mentioned in " + context
		plainBody := fmt.Sprintf("You were mentioned by %s:\n\n%s", senderName, body)
		htmlContent := fmt.Sprintf(
			`<tr><td style="padding:28px 32px;font-size:15px;color:#333;line-height:1.6">`+
				`<p style="margin:0 0 12px"><strong>%s</strong> mentioned you in <em>%s</em>:</p>`+
				`<blockquote style="margin:0;padding:12px 16px;background:#f8f8f8;border-left:4px solid #1a5fb4;border-radius:4px;font-size:14px;color:#555">%s</blockquote>`+
				`</td></tr>`,
			senderName, context, plainBody,
		)
		go ns.email.SendHTML(u.Email, subject,
			WrapHTML("Mention Notification", htmlContent),
			WrapText("Mention Notification", plainBody))
	}
}

// NotifyCardAssignment sends an email when a card is assigned to a user.
func (ns *NotificationService) NotifyCardAssignment(card models.Card, assignee models.User, assigner models.User) {
	if assignee.ID == assigner.ID {
		return
	}
	if !assignee.EmailNotifications {
		return
	}
	if appws.IsUserOnline(assignee.ID) {
		return
	}
	subject := fmt.Sprintf("Card assigned: %s", card.Title)
	plainBody := fmt.Sprintf("%s assigned you to the card \"%s\".", assigner.DisplayName, card.Title)
	htmlContent := fmt.Sprintf(
		`<tr><td style="padding:28px 32px;font-size:15px;color:#333;line-height:1.6">`+
			`<p style="margin:0 0 8px"><strong>%s</strong> assigned you to a card:</p>`+
			`<div style="padding:12px 16px;background:#f8f8f8;border-left:4px solid #1a5fb4;border-radius:4px;font-size:14px;font-weight:bold;color:#333">%s</div>`+
			`</td></tr>`,
		assigner.DisplayName, card.Title,
	)
	go ns.email.SendHTML(assignee.Email, subject,
		WrapHTML("Card Assignment", htmlContent),
		WrapText("Card Assignment", plainBody))
}

// NotifyNewDM sends email notifications to DM conversation members who are offline.
func (ns *NotificationService) NotifyNewDM(msg models.ConversationMessage, sender models.User) {
	var memberIDs []uint
	database.DB.Model(&models.ConversationMember{}).
		Where("conversation_id = ?", msg.ConversationID).
		Pluck("user_id", &memberIDs)

	for _, uid := range memberIDs {
		if uid == sender.ID {
			continue
		}
		var u models.User
		if err := database.DB.First(&u, uid).Error; err != nil {
			continue
		}
		if !u.EmailNotifications {
			continue
		}
		if appws.IsUserOnline(uid) {
			continue
		}
		preview := msg.Body
		if r := []rune(preview); len(r) > 100 {
			preview = string(r[:100]) + "..."
		}
		preview = strings.TrimSpace(preview)
		subject := fmt.Sprintf("New message from %s", sender.DisplayName)
		plainBody := fmt.Sprintf("%s sent you a message:\n\n%s", sender.DisplayName, preview)
		htmlContent := fmt.Sprintf(
			`<tr><td style="padding:28px 32px;font-size:15px;color:#333;line-height:1.6">`+
				`<p style="margin:0 0 12px"><strong>%s</strong> sent you a message:</p>`+
				`<blockquote style="margin:0;padding:12px 16px;background:#f8f8f8;border-left:4px solid #1a5fb4;border-radius:4px;font-size:14px;color:#555">%s</blockquote>`+
				`</td></tr>`,
			sender.DisplayName, preview,
		)
		go ns.email.SendHTML(u.Email, subject,
			WrapHTML("New Message", htmlContent),
			WrapText("New Message", plainBody))
	}
}
