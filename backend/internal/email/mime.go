package email

import (
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net/url"
	"strings"

	"github.com/emersion/go-message"
	"golang.org/x/text/encoding/ianaindex"

	"github.com/helpdesk/backend/internal/textutil"
)

func init() {
	message.CharsetReader = charsetReader
}

func charsetReader(charset string, r io.Reader) (io.Reader, error) {
	enc, err := ianaindex.IANA.Encoding(charset)
	if err != nil || enc == nil {
		return r, nil
	}
	return enc.NewDecoder().Reader(r), nil
}

// decodeHeader decodes RFC 2047 encoded-words (e.g. "=?Windows-1252?Q?caf=E9?=")
// found in mail headers. The stdlib decoder only knows UTF-8, ISO-8859-1 and
// US-ASCII, so charsets such as Windows-1252 need CharsetReader to resolve.
// Headers that are not encoded, or that fail to decode, are returned as-is.
func decodeHeader(s string) string {
	if s == "" {
		return ""
	}
	dec := &mime.WordDecoder{CharsetReader: charsetReader}
	decoded, err := dec.DecodeHeader(s)
	if err != nil {
		return headerLine(textutil.ToValidUTF8(s))
	}
	return headerLine(textutil.ToValidUTF8(decoded))
}

// headerLine replaces control characters with spaces. Encoded-words can decode
// to CR or LF, and such a value written back into an outgoing header would end
// it and start new headers chosen by the sender of the original mail.
func headerLine(s string) string {
	return strings.Map(func(r rune) rune {
		if (r < 0x20 && r != '\t') || r == 0x7f {
			return ' '
		}
		return r
	}, s)
}

type Attachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Data        []byte `json:"-"`
	Size        int    `json:"size"`
}

type ParsedBody struct {
	Text         string
	HTML         string
	Subject      string
	To           []string
	Cc           []string
	Attachments  []Attachment
	ThreadTopic  string
	ThreadIndex  string   // Raw Thread-Index header (base64)
	References   []string // Message-IDs from the References header
	inlineImages []string // base64 <img> tags for inline images without Content-ID
}

func ParseMIMEBody(raw []byte) ParsedBody {
	r := strings.NewReader(string(raw))
	entity, err := message.Read(r)
	if err != nil {
		return ParsedBody{Text: textutil.ToValidUTF8(string(raw))}
	}

	var result ParsedBody
	cidMap := make(map[string]string) // cid -> data URI

	if subj := entity.Header.Get("Subject"); subj != "" {
		result.Subject = decodeHeader(subj)
	}

	if topic := entity.Header.Get("Thread-Topic"); topic != "" {
		result.ThreadTopic = decodeHeader(topic)
	}

	if ti := entity.Header.Get("Thread-Index"); ti != "" {
		result.ThreadIndex = strings.TrimSpace(ti)
	}

	// Parse To header
	if to := entity.Header.Get("To"); to != "" {
		for _, addr := range strings.Split(to, ",") {
			addr = strings.TrimSpace(addr)
			if addr != "" {
				result.To = append(result.To, addr)
			}
		}
	}

	// Parse Cc header
	if cc := entity.Header.Get("Cc"); cc != "" {
		for _, addr := range strings.Split(cc, ",") {
			addr = strings.TrimSpace(addr)
			if addr != "" {
				result.Cc = append(result.Cc, addr)
			}
		}
	}

	// Parse References header for thread matching
	if refs := entity.Header.Get("References"); refs != "" {
		for _, ref := range strings.Fields(refs) {
			ref = strings.TrimSpace(ref)
			if ref != "" {
				result.References = append(result.References, ref)
			}
		}
	}

	collectParts(entity, &result, cidMap)

	// Replace cid: references in HTML with inline base64 data URIs
	if result.HTML != "" && len(cidMap) > 0 {
		for cid, dataURI := range cidMap {
			result.HTML = strings.ReplaceAll(result.HTML, "cid:"+cid, dataURI)
		}
	}

	// Append any inline images that had no Content-ID to the HTML body
	if len(result.inlineImages) > 0 {
		if result.HTML == "" {
			// Convert plain text to basic HTML so we can embed images
			result.HTML = "<pre>" + result.Text + "</pre>"
		}
		result.HTML += strings.Join(result.inlineImages, "")
	}

	return result
}

func collectParts(e *message.Entity, result *ParsedBody, cidMap map[string]string) {
	mediaType, params, _ := e.Header.ContentType()

	if mr := e.MultipartReader(); mr != nil {
		for {
			part, err := mr.NextPart()
			if err != nil {
				break
			}
			collectParts(part, result, cidMap)
		}
		return
	}

	body, err := io.ReadAll(e.Body)
	if err != nil {
		return
	}
	if strings.HasPrefix(mediaType, "text/") || mediaType == "" {
		body = decodeTransferEncoding(e.Header.Get("Content-Transfer-Encoding"), body)
	}

	// Determine disposition and filename before deciding inline vs attachment behavior.
	disp := strings.ToLower(e.Header.Get("Content-Disposition"))
	isAttachment := strings.HasPrefix(disp, "attachment")
	isInline := strings.HasPrefix(disp, "inline")
	filename := extractFilename(e, params)
	hasFilename := filename != ""

	// Check for Content-ID (inline attachment for cid: references)
	// Only treat non-text parts as inline resources; text/html and text/plain
	// parts may carry a Content-ID in multipart/related messages but still
	// contain the actual message body.
	contentID := e.Header.Get("Content-Id")
	if contentID != "" && !strings.HasPrefix(mediaType, "text/") {
		cid := strings.TrimPrefix(strings.TrimSuffix(contentID, ">"), "<")
		if strings.HasPrefix(mediaType, "image/") {
			dataURI := fmt.Sprintf("data:%s;base64,%s", mediaType, base64.StdEncoding.EncodeToString(body))
			cidMap[cid] = dataURI
			// Inline CID images are part of the message body, not downloadable attachments.
			if isInline || !isAttachment {
				return
			}
		}
	}

	switch {
	case strings.HasPrefix(mediaType, "text/html") && !isAttachment && !hasFilename:
		if result.HTML == "" {
			result.HTML = textutil.ToValidUTF8(string(body))
		}
	case strings.HasPrefix(mediaType, "text/plain") && !isAttachment && !hasFilename:
		if result.Text == "" {
			result.Text = textutil.ToValidUTF8(string(body))
		}
	case (mediaType == "" || strings.HasPrefix(mediaType, "text")) && !isAttachment && !hasFilename:
		if result.Text == "" {
			result.Text = textutil.ToValidUTF8(string(body))
		}
	case isInline && strings.HasPrefix(mediaType, "image/"):
		// Inline image without Content-ID — embed directly as base64 img tag
		dataURI := fmt.Sprintf("data:%s;base64,%s", mediaType, base64.StdEncoding.EncodeToString(body))
		imgTag := fmt.Sprintf(`<img src="%s" />`, dataURI)
		result.inlineImages = append(result.inlineImages, imgTag)
	default:
		// Treat as attachment
		if filename == "" {
			ext := ".bin"
			exts, _ := mime.ExtensionsByType(mediaType)
			if len(exts) > 0 {
				ext = exts[0]
			}
			filename = fmt.Sprintf("attachment%s", ext)
		}
		result.Attachments = append(result.Attachments, Attachment{
			Filename:    filename,
			ContentType: mediaType,
			Data:        body,
			Size:        len(body),
		})
	}
}

func decodeTransferEncoding(encoding string, body []byte) []byte {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "quoted-printable":
		decoded, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(string(body))))
		if err == nil {
			return decoded
		}
	case "base64":
		clean := strings.ReplaceAll(string(body), "\r", "")
		clean = strings.ReplaceAll(clean, "\n", "")
		decoded, err := base64.StdEncoding.DecodeString(clean)
		if err == nil {
			return decoded
		}
	}
	return body
}

func extractFilename(e *message.Entity, params map[string]string) string {
	// Try Content-Disposition filename
	disp := e.Header.Get("Content-Disposition")
	if disp != "" {
		_, dparams, err := mime.ParseMediaType(disp)
		if err == nil {
			if name, ok := dparams["filename"]; ok {
				return name
			}
			if name, ok := dparams["filename*"]; ok {
				return decodeRFC2231Value(name)
			}
		}
	}
	// Try Content-Type name parameter
	if name, ok := params["name"]; ok {
		return name
	}
	if name, ok := params["name*"]; ok {
		return decodeRFC2231Value(name)
	}
	return ""
}

func decodeRFC2231Value(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	parts := strings.SplitN(v, "'", 3)
	if len(parts) == 3 {
		decoded, err := url.QueryUnescape(parts[2])
		if err == nil && decoded != "" {
			return decoded
		}
	}
	decoded, err := url.QueryUnescape(v)
	if err == nil && decoded != "" {
		return decoded
	}
	return v
}
