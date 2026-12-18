package models

import "time"

// IMAPProcessedMessage records an incoming mail the IMAP poller has handled
// (turned into a ticket or a reply), so it is never handled twice — also when
// the server cannot MOVE it out of the source mailbox and it stays there, and
// for mails without a Message-ID. Key is "mid:"+SHA-256(Message-ID) or, for
// mails without one, "raw:"+SHA-256(the raw message).
type IMAPProcessedMessage struct {
	ID        uint      `gorm:"primaryKey"`
	Key       string    `gorm:"column:dedup_key;size:80;not null;uniqueIndex"`
	CreatedAt time.Time `gorm:"index"`
}
