package email

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"net/smtp"
	"regexp"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/helpdesk/backend/internal/models"
)

// ReplyHeaders carries threading headers for outgoing emails.
type ReplyHeaders struct {
	InReplyTo   string   // Message-ID of the last message in the thread
	References  []string // All Message-IDs in the thread, in order
	ThreadTopic string   // Thread-Topic header (Outlook threading)
	ThreadIndex string   // Base Thread-Index from inbound (base64)
}

// buildChildThreadIndex creates a child Thread-Index by appending a 5-byte
// FILETIME-based timestamp delta to the parent's base value. If the parent
// index is missing or invalid, it returns an empty string.
func buildChildThreadIndex(parentBase64 string) string {
	if parentBase64 == "" {
		return ""
	}
	parent, err := base64.StdEncoding.DecodeString(parentBase64)
	if err != nil {
		// Try with padding stripped (some mailers omit padding)
		parent, err = base64.RawStdEncoding.DecodeString(parentBase64)
		if err != nil {
			return ""
		}
	}
	if len(parent) < 22 {
		return ""
	}

	// FILETIME: 100-nanosecond intervals since 1601-01-01
	epoch := time.Date(1601, 1, 1, 0, 0, 0, 0, time.UTC)
	ft := uint64(time.Since(epoch)) / 100 // convert to FILETIME units

	// Child response bytes: 5 bytes containing the high 30 bits of (FILETIME >> 18)
	// plus 1 bit for random and 1 reserved bit.
	delta := ft >> 18
	var child [5]byte
	child[0] = byte(delta >> 24)
	child[1] = byte(delta >> 16)
	child[2] = byte(delta >> 8)
	child[3] = byte(delta)
	// 5th byte: top 2 bits from the delta's low bits, rest random
	randByte := make([]byte, 1)
	rand.Read(randByte)
	child[4] = byte(delta<<6) | (randByte[0] & 0x3F)

	result := append(parent, child[:]...)
	return base64.StdEncoding.EncodeToString(result)
}

// OutgoingAttachment is a file sent along with a reply as a regular MIME attachment.
type OutgoingAttachment struct {
	Filename    string
	ContentType string
	Data        []byte
}

// SendReply sends an email reply to the ticket requester (and Cc recipients) via SMTP.
// Returns the generated Message-ID and the raw message bytes.
func SendReply(cfg models.EmailSettings, to string, cc []string, subject, textBody, htmlBody string, headers ReplyHeaders, attachments []OutgoingAttachment) (string, []byte, error) {
	if cfg.SMTPHost == "" {
		return "", nil, fmt.Errorf("SMTP not configured")
	}

	from := cfg.SMTPFrom
	if from == "" {
		from = cfg.SMTPUser
	}
	port := cfg.SMTPPort
	if port == 0 {
		port = 587
	}
	addr := net.JoinHostPort(cfg.SMTPHost, fmt.Sprintf("%d", port))

	// Generate a unique Message-ID for this outgoing email
	randBytes := make([]byte, 16)
	rand.Read(randBytes)
	domain := cfg.SMTPHost
	if idx := strings.Index(from, "@"); idx >= 0 {
		domain = from[idx+1:]
		if end := strings.Index(domain, ">"); end >= 0 {
			domain = domain[:end]
		}
	}
	messageID := fmt.Sprintf("<%x.%d@%s>", randBytes, time.Now().UnixNano(), domain)

	msgBytes := buildMessage(from, to, cc, subject, messageID, textBody, htmlBody, headers, attachments)

	// Connect and send
	if cfg.SMTPTLS && port == 465 {
		// Implicit TLS (SMTPS)
		tlsConfig := &tls.Config{ServerName: cfg.SMTPHost}
		conn, err := tls.Dial("tcp", addr, tlsConfig)
		if err != nil {
			return "", nil, fmt.Errorf("smtp tls dial: %w", err)
		}
		defer conn.Close()

		c, err := smtp.NewClient(conn, cfg.SMTPHost)
		if err != nil {
			return "", nil, fmt.Errorf("smtp new client: %w", err)
		}
		defer c.Close()

		if err := smtpSend(c, cfg, from, to, cc, msgBytes); err != nil {
			return "", nil, err
		}
	} else {
		// STARTTLS or plain
		c, err := smtp.Dial(addr)
		if err != nil {
			return "", nil, fmt.Errorf("smtp dial: %w", err)
		}
		defer c.Close()

		if cfg.SMTPTLS {
			tlsConfig := &tls.Config{ServerName: cfg.SMTPHost}
			if err := c.StartTLS(tlsConfig); err != nil {
				return "", nil, fmt.Errorf("smtp starttls: %w", err)
			}
		}

		if err := smtpSend(c, cfg, from, to, cc, msgBytes); err != nil {
			return "", nil, err
		}
	}

	return messageID, msgBytes, nil
}

// Colors mirror the Mantine tokens used by the web UI (gray-1/gray-3/gray-5 in
// light mode, dark-6/dark-4/dark-3 in dark mode) so a reply looks the same in
// the composer, the ticket view and the recipient's inbox.
const (
	blockquoteStyle = "margin:8px 0;padding:8px 16px;background-color:#f1f3f5;border-left:3px solid #adb5bd;border-radius:4px;"
	codeStyle       = "background-color:#f1f3f5;border:1px solid #dee2e6;border-radius:4px;padding:1px 4px;font-family:ui-monospace,SFMono-Regular,Menlo,Monaco,Consolas,monospace;font-size:0.875em;"
	preStyle        = "background-color:#f1f3f5;border:1px solid #dee2e6;border-radius:4px;padding:12px;overflow-x:auto;font-family:ui-monospace,SFMono-Regular,Menlo,Monaco,Consolas,monospace;"
	preCodeStyle    = "background:none;border:none;border-radius:0;padding:0;font-family:inherit;font-size:inherit;"
)

// emailCSS only has to cover clients that honour <style>; the inline
// attributes added by applyInlineStyles carry the light-mode appearance
// everywhere else. Dark-mode rules need !important to beat those attributes.
const emailCSS = `
blockquote { margin: 8px 0; padding: 8px 16px; background-color: #f1f3f5; border-left: 3px solid #adb5bd; border-radius: 4px; }
code { background-color: #f1f3f5; border: 1px solid #dee2e6; border-radius: 4px; padding: 1px 4px; font-size: 0.875em; }
pre { background-color: #f1f3f5; border: 1px solid #dee2e6; border-radius: 4px; padding: 12px; overflow-x: auto; }
pre code { background: none; border: none; border-radius: 0; padding: 0; font-size: inherit; }
img { max-width: 100%; height: auto; }
@media (prefers-color-scheme: dark) {
  blockquote { background-color: #2e2e2e !important; border-left-color: #696969 !important; color: #c9c9c9 !important; }
  code, pre { background-color: #2e2e2e !important; border-color: #424242 !important; color: #c9c9c9 !important; }
  pre code { background: none !important; border: none !important; }
}
`

var (
	preBlockRegex  = regexp.MustCompile(`(?is)<pre(\s[^>]*)?>.*?</pre>`)
	openTagRegexes = map[string]*regexp.Regexp{
		"pre":        regexp.MustCompile(`(?is)<pre(\s[^>]*)?>`),
		"code":       regexp.MustCompile(`(?is)<code(\s[^>]*)?>`),
		"blockquote": regexp.MustCompile(`(?is)<blockquote(\s[^>]*)?>`),
	}
)

// addStyleAttr adds style to every opening tag of the given name that does not
// already carry one, leaving author-supplied styles untouched.
func addStyleAttr(html, tag, style string) string {
	return openTagRegexes[tag].ReplaceAllStringFunc(html, func(match string) string {
		if strings.Contains(strings.ToLower(match), "style=") {
			return match
		}
		return match[:len(match)-1] + ` style="` + style + `">`
	})
}

// applyInlineStyles inlines the code and quote styles onto the elements
// themselves, because Gmail and Outlook drop or mangle <style> blocks.
func applyInlineStyles(html string) string {
	// Code blocks first: the <code> inside a <pre> must reset rather than
	// repeat the surrounding box, and styling it here makes the generic
	// <code> pass below skip it.
	html = preBlockRegex.ReplaceAllStringFunc(html, func(block string) string {
		block = addStyleAttr(block, "code", preCodeStyle)
		return addStyleAttr(block, "pre", preStyle)
	})
	html = addStyleAttr(html, "pre", preStyle)
	html = addStyleAttr(html, "code", codeStyle)
	return addStyleAttr(html, "blockquote", blockquoteStyle)
}

func wrapHTML(body string) string {
	return `<!DOCTYPE html><html><head><meta charset="utf-8">` +
		`<meta name="color-scheme" content="light dark">` +
		`<meta name="supported-color-schemes" content="light dark">` +
		`<style>` + emailCSS + `</style></head><body>` +
		applyInlineStyles(body) + `</body></html>`
}

type cidAttachment struct {
	cid         string
	contentType string
	data        []byte
}

var dataURIRegex = regexp.MustCompile(`(?i)(<img[^>]+src=")data:([^;]+);base64,([^"]+)("[^>]*>)`)

// extractInlineImages finds data: URIs in <img> tags and replaces them with cid: references.
func extractInlineImages(html string) (string, []cidAttachment) {
	var parts []cidAttachment
	counter := 0

	result := dataURIRegex.ReplaceAllStringFunc(html, func(match string) string {
		groups := dataURIRegex.FindStringSubmatch(match)
		if len(groups) < 5 {
			return match
		}
		contentType := groups[2]
		b64Data := groups[3]

		data, err := base64.StdEncoding.DecodeString(b64Data)
		if err != nil {
			// Try RawStdEncoding (no padding)
			data, err = base64.RawStdEncoding.DecodeString(b64Data)
			if err != nil {
				return match
			}
		}

		counter++
		cid := fmt.Sprintf("img%d@helpdesk", counter)

		parts = append(parts, cidAttachment{
			cid:         cid,
			contentType: contentType,
			data:        data,
		})

		return groups[1] + "cid:" + cid + groups[4]
	})

	return result, parts
}

// buildMessage assembles the raw RFC 5322 message. Without attachments the
// body is multipart/alternative (optionally with a multipart/related HTML
// branch for inline images); with attachments that whole body becomes the
// first part of a multipart/mixed message.
func buildMessage(from, to string, cc []string, subject, messageID, textBody, htmlBody string, headers ReplyHeaders, attachments []OutgoingAttachment) []byte {
	altBoundary := "----=_HelpDeskBoundary_alt"
	relBoundary := "----=_HelpDeskBoundary_rel"
	mixBoundary := "----=_HelpDeskBoundary_mix"

	// Extract inline base64 images from HTML and convert to CID attachments
	var cidParts []cidAttachment
	processedHTML := htmlBody
	if processedHTML != "" {
		processedHTML, cidParts = extractInlineImages(processedHTML)
	}

	var msg strings.Builder

	// Every value goes through headerLine: subjects, thread topics, references
	// and Cc addresses come from received mail, and stored tickets may predate
	// the cleanup done when mail is parsed.
	writeHeader := func(name, value string) {
		msg.WriteString(name + ": " + headerLine(value) + "\r\n")
	}

	writeHeader("From", from)
	writeHeader("To", to)
	if len(cc) > 0 {
		writeHeader("Cc", strings.Join(cc, ", "))
	}
	writeHeader("Subject", mime.QEncoding.Encode("utf-8", headerLine(subject)))
	writeHeader("Message-ID", messageID)
	if headers.InReplyTo != "" {
		writeHeader("In-Reply-To", headers.InReplyTo)
	}
	if len(headers.References) > 0 {
		writeHeader("References", strings.Join(headers.References, " "))
	}
	if headers.ThreadTopic != "" {
		writeHeader("Thread-Topic", headers.ThreadTopic)
	}
	if childIdx := buildChildThreadIndex(headers.ThreadIndex); childIdx != "" {
		writeHeader("Thread-Index", childIdx)
	}
	msg.WriteString("Date: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\n")
	msg.WriteString("MIME-Version: 1.0\r\n")

	// The content part holds the text/HTML bodies and any inline images.
	var content strings.Builder
	if len(cidParts) > 0 {
		// multipart/alternative with a multipart/related HTML branch.
		// This layout is more broadly compatible across mail clients.
		writePlainTextPart(&content, altBoundary, textBody)

		content.WriteString("--" + altBoundary + "\r\n")
		content.WriteString("Content-Type: multipart/related; boundary=\"" + relBoundary + "\"\r\n")
		content.WriteString("\r\n")

		writeHTMLPart(&content, relBoundary, processedHTML)

		for _, cp := range cidParts {
			content.WriteString("--" + relBoundary + "\r\n")
			content.WriteString("Content-Type: " + headerLine(cp.contentType) + "\r\n")
			content.WriteString("Content-Transfer-Encoding: base64\r\n")
			content.WriteString("Content-ID: <" + cp.cid + ">\r\n")
			content.WriteString("Content-Disposition: inline\r\n")
			content.WriteString("\r\n")
			writeBase64Wrapped(&content, cp.data)
			content.WriteString("\r\n")
		}

		content.WriteString("--" + relBoundary + "--\r\n")
		content.WriteString("--" + altBoundary + "--\r\n")
	} else {
		// Simple multipart/alternative (no inline images)
		writeAlternativeParts(&content, altBoundary, textBody, processedHTML)
	}
	contentType := "multipart/alternative; boundary=\"" + altBoundary + "\""

	if len(attachments) == 0 {
		msg.WriteString("Content-Type: " + contentType + "\r\n\r\n")
		msg.WriteString(content.String())
		return []byte(msg.String())
	}

	msg.WriteString("Content-Type: multipart/mixed; boundary=\"" + mixBoundary + "\"\r\n\r\n")
	msg.WriteString("--" + mixBoundary + "\r\n")
	msg.WriteString("Content-Type: " + contentType + "\r\n\r\n")
	msg.WriteString(content.String())
	for _, att := range attachments {
		writeAttachmentPart(&msg, mixBoundary, att)
	}
	msg.WriteString("--" + mixBoundary + "--\r\n")
	return []byte(msg.String())
}

// writeAttachmentPart writes one file as a base64 attachment part. Filenames
// are encoded per RFC 2231 by mime.FormatMediaType, so non-ASCII names survive.
func writeAttachmentPart(msg *strings.Builder, boundary string, att OutgoingAttachment) {
	filename := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, att.Filename)
	if filename == "" {
		filename = "attachment"
	}

	mediaType, params, err := mime.ParseMediaType(att.ContentType)
	if err != nil {
		mediaType, params = "application/octet-stream", map[string]string{}
	}
	params["name"] = filename
	contentType := mime.FormatMediaType(mediaType, params)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": filename})
	if disposition == "" {
		disposition = "attachment"
	}

	msg.WriteString("--" + boundary + "\r\n")
	msg.WriteString("Content-Type: " + contentType + "\r\n")
	msg.WriteString("Content-Transfer-Encoding: base64\r\n")
	msg.WriteString("Content-Disposition: " + disposition + "\r\n")
	msg.WriteString("\r\n")
	writeBase64Wrapped(msg, att.Data)
	msg.WriteString("\r\n")
}

func writeAlternativeParts(msg *strings.Builder, boundary, textBody, htmlBody string) {
	writePlainTextPart(msg, boundary, textBody)

	// HTML part
	if htmlBody != "" {
		writeHTMLPart(msg, boundary, htmlBody)
	}

	msg.WriteString("--" + boundary + "--\r\n")
}

func writePlainTextPart(msg *strings.Builder, boundary, textBody string) {
	msg.WriteString("--" + boundary + "\r\n")
	msg.WriteString("Content-Type: text/plain; charset=\"utf-8\"\r\n")
	msg.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	msg.WriteString(encodeQuotedPrintable(textBody) + "\r\n")
}

func writeHTMLPart(msg *strings.Builder, boundary, htmlBody string) {
	msg.WriteString("--" + boundary + "\r\n")
	msg.WriteString("Content-Type: text/html; charset=\"utf-8\"\r\n")
	msg.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	msg.WriteString(encodeQuotedPrintable(wrapHTML(htmlBody)) + "\r\n")
}

func encodeQuotedPrintable(s string) string {
	var buf bytes.Buffer
	w := quotedprintable.NewWriter(&buf)
	_, _ = w.Write([]byte(s))
	_ = w.Close()
	return buf.String()
}

func writeBase64Wrapped(msg *strings.Builder, data []byte) {
	encoded := base64.StdEncoding.EncodeToString(data)
	// Wrap at 76 characters per RFC 2045
	for len(encoded) > 76 {
		msg.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}
	if len(encoded) > 0 {
		msg.WriteString(encoded + "\r\n")
	}
}

func envelopeAddress(addr, field string) (string, error) {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return "", fmt.Errorf("%s address is empty", field)
	}
	if strings.ContainsAny(trimmed, "\r\n") {
		return "", fmt.Errorf("%s address contains invalid control characters", field)
	}
	parsed, err := netmail.ParseAddress(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid %s address: %w", field, err)
	}
	return parsed.Address, nil
}

func smtpSend(c *smtp.Client, cfg models.EmailSettings, from, to string, cc []string, msg []byte) error {
	if cfg.SMTPUser != "" && cfg.SMTPPassword != "" {
		auth := smtp.PlainAuth("", cfg.SMTPUser, cfg.SMTPPassword, cfg.SMTPHost)
		if err := c.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	// MAIL FROM requires a bare email address, not "Name" <addr> format.
	envelopeFrom := from
	if parsed, err := netmail.ParseAddress(from); err == nil {
		envelopeFrom = parsed.Address
	}
	if err := c.Mail(envelopeFrom); err != nil {
		return fmt.Errorf("smtp mail: %w", err)
	}
	envelopeTo, err := envelopeAddress(to, "to")
	if err != nil {
		return err
	}
	if err := c.Rcpt(envelopeTo); err != nil {
		return fmt.Errorf("smtp rcpt: %w", err)
	}
	for _, addr := range cc {
		envelopeCC, err := envelopeAddress(addr, "cc")
		if err != nil {
			slog.Warn("skipping invalid cc address", "cc", addr, "error", err)
			continue
		}
		if err := c.Rcpt(envelopeCC); err != nil {
			return fmt.Errorf("smtp rcpt cc %s: %w", addr, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp close data: %w", err)
	}
	return c.Quit()
}

// StoreSentEmail appends the raw message to the configured sent mailbox via IMAP.
func StoreSentEmail(cfg models.EmailSettings, rawMsg []byte) error {
	if cfg.SentMailbox == "" || cfg.IMAPHost == "" {
		return nil
	}

	return withIMAPRetry(context.Background(), func() error {
		c, err := connect(cfg)
		if err != nil {
			return fmt.Errorf("imap connect for sent: %w", err)
		}
		defer c.Close()

		if err := c.Login(cfg.IMAPUser, cfg.IMAPPassword).Wait(); err != nil {
			return fmt.Errorf("imap login for sent: %w", err)
		}

		appendCmd := c.Append(cfg.SentMailbox, int64(len(rawMsg)), &imap.AppendOptions{
			Flags: []imap.Flag{imap.FlagSeen},
		})
		if _, err := appendCmd.Write(rawMsg); err != nil {
			return fmt.Errorf("imap append write: %w", err)
		}
		if err := appendCmd.Close(); err != nil {
			return fmt.Errorf("imap append close: %w", err)
		}

		return nil
	})
}

// MoveToDeletedMailbox moves emails identified by their Message-IDs from the
// inbox to the configured deleted mailbox via IMAP MOVE (or COPY+delete fallback).
func MoveToDeletedMailbox(cfg models.EmailSettings, messageIDs []string) error {
	if cfg.DeletedMailbox == "" || cfg.IMAPHost == "" || len(messageIDs) == 0 {
		return nil
	}

	return withIMAPRetry(context.Background(), func() error {
		c, err := connect(cfg)
		if err != nil {
			return fmt.Errorf("imap connect for delete: %w", err)
		}
		defer c.Close()

		if err := c.Login(cfg.IMAPUser, cfg.IMAPPassword).Wait(); err != nil {
			return fmt.Errorf("imap login for delete: %w", err)
		}

		mailbox := cfg.IMAPMailbox
		if mailbox == "" {
			mailbox = "INBOX"
		}
		if _, err := c.Select(mailbox, nil).Wait(); err != nil {
			return fmt.Errorf("imap select %s: %w", mailbox, err)
		}

		// Search for each Message-ID and collect UIDs
		var allUIDs []imap.UID
		for _, mid := range messageIDs {
			// Ensure angle brackets for IMAP header search — the raw header
			// contains them even though the envelope strips them.
			searchMID := mid
			if !strings.HasPrefix(searchMID, "<") {
				searchMID = "<" + searchMID + ">"
			}
			criteria := &imap.SearchCriteria{
				Header: []imap.SearchCriteriaHeaderField{
					{Key: "Message-ID", Value: searchMID},
				},
			}
			searchData, err := c.UIDSearch(criteria, nil).Wait()
			if err != nil {
				continue
			}
			allUIDs = append(allUIDs, searchData.AllUIDs()...)
		}

		if len(allUIDs) == 0 {
			return nil
		}

		uidSet := imap.UIDSetNum(allUIDs...)

		// Try MOVE first, fall back to COPY+delete
		moveCmd := c.Move(uidSet, cfg.DeletedMailbox)
		if _, err := moveCmd.Wait(); err != nil {
			// Fallback: COPY then mark deleted and expunge
			copyCmd := c.Copy(uidSet, cfg.DeletedMailbox)
			if _, err := copyCmd.Wait(); err != nil {
				return fmt.Errorf("imap copy to %s: %w", cfg.DeletedMailbox, err)
			}
			storeCmd := c.Store(uidSet, &imap.StoreFlags{
				Op:    imap.StoreFlagsAdd,
				Flags: []imap.Flag{imap.FlagDeleted},
			}, nil)
			for {
				msg := storeCmd.Next()
				if msg == nil {
					break
				}
				for msg.Next() != nil {
				}
			}
			_ = storeCmd.Close()
			expungeCmd := c.Expunge()
			for expungeCmd.Next() != 0 {
			}
			if err := expungeCmd.Close(); err != nil {
				return fmt.Errorf("imap expunge: %w", err)
			}
		}

		return nil
	})
}
