package email

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	netmail "net/mail"
	"strings"
	"testing"
)

func TestApplyInlineStyles(t *testing.T) {
	out := applyInlineStyles(`<blockquote><p>quoted</p></blockquote><p>an <code>inline</code> bit</p><pre><code class="language-go">x := 1</code></pre>`)

	if !strings.Contains(out, `<blockquote style="`+blockquoteStyle+`">`) {
		t.Errorf("blockquote not styled: %s", out)
	}
	if !strings.Contains(out, `<code style="`+codeStyle+`">inline</code>`) {
		t.Errorf("inline code not styled: %s", out)
	}
	if !strings.Contains(out, `<pre style="`+preStyle+`">`) {
		t.Errorf("code block not styled: %s", out)
	}
	if !strings.Contains(out, `<code class="language-go" style="`+preCodeStyle+`">`) {
		t.Errorf("code inside pre should reset, not repeat, the box: %s", out)
	}
}

func TestApplyInlineStylesKeepsAuthorStyles(t *testing.T) {
	in := `<blockquote style="color:red">quoted</blockquote>`
	if out := applyInlineStyles(in); out != in {
		t.Errorf("expected existing style attribute to be preserved, got %s", out)
	}
}

func TestEncodeQuotedPrintable_NoMalformedSoftBreak(t *testing.T) {
	input := strings.Repeat("A", 90)
	encoded := encodeQuotedPrintable(input)

	if strings.Contains(encoded, "=\r\r\n") {
		t.Fatalf("found malformed quoted-printable soft break sequence: %q", encoded)
	}
	if !strings.Contains(encoded, "=\r\n") {
		t.Fatalf("expected at least one quoted-printable soft break in encoded output: %q", encoded)
	}
}

func parseTestMessage(t *testing.T, raw []byte) (string, map[string]string, *multipart.Reader) {
	t.Helper()
	m, err := netmail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("parse message: %v", err)
	}
	mediaType, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil {
		t.Fatalf("parse content type: %v", err)
	}
	return mediaType, params, multipart.NewReader(m.Body, params["boundary"])
}

func TestBuildMessageWithoutAttachmentsIsAlternative(t *testing.T) {
	raw := buildMessage("a@example.com", "b@example.com", nil, "Hi", "<id@example.com>", "hello", "<p>hello</p>", ReplyHeaders{}, nil)
	mediaType, _, _ := parseTestMessage(t, raw)
	if mediaType != "multipart/alternative" {
		t.Fatalf("expected multipart/alternative, got %s", mediaType)
	}
}

func TestBuildMessageWithAttachments(t *testing.T) {
	pdf := []byte("%PDF-1.4 fake pdf bytes \x00\x01\x02")
	atts := []OutgoingAttachment{
		{Filename: "report.pdf", ContentType: "application/pdf", Data: pdf},
		{Filename: "résumé ✓.txt", ContentType: "text/plain; charset=utf-8", Data: []byte("héllo")},
		{Filename: "weird", ContentType: "not a media type", Data: []byte("x")},
	}
	html := `<p>see <img src="data:image/png;base64,iVBORw0KGgo="></p>`
	raw := buildMessage("a@example.com", "b@example.com", nil, "Hi", "<id@example.com>", "see attached", html, ReplyHeaders{}, atts)

	mediaType, _, mr := parseTestMessage(t, raw)
	if mediaType != "multipart/mixed" {
		t.Fatalf("expected multipart/mixed, got %s", mediaType)
	}

	first, err := mr.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	if ct, _, _ := mime.ParseMediaType(first.Header.Get("Content-Type")); ct != "multipart/alternative" {
		t.Fatalf("first part should be multipart/alternative, got %s", ct)
	}
	body, _ := io.ReadAll(first)
	if !strings.Contains(string(body), "multipart/related") || !strings.Contains(string(body), "cid:img1@helpdesk") {
		t.Errorf("inline images should still be sent as CID parts inside the body part: %s", body)
	}

	want := []struct {
		name, ctype string
		data        []byte
	}{
		{"report.pdf", "application/pdf", pdf},
		{"résumé ✓.txt", "text/plain", []byte("héllo")},
		{"weird", "application/octet-stream", []byte("x")},
	}
	for _, w := range want {
		part, err := mr.NextPart()
		if err != nil {
			t.Fatalf("missing attachment %s: %v", w.name, err)
		}
		if got := part.FileName(); got != w.name {
			t.Errorf("filename: got %q want %q", got, w.name)
		}
		if ct, _, _ := mime.ParseMediaType(part.Header.Get("Content-Type")); ct != w.ctype {
			t.Errorf("%s content type: got %s want %s", w.name, ct, w.ctype)
		}
		disp, _, _ := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		if disp != "attachment" {
			t.Errorf("%s disposition: got %s", w.name, disp)
		}
		decoded, err := io.ReadAll(part)
		if err != nil {
			t.Fatal(err)
		}
		if got := decodeTestBase64(t, decoded); !bytes.Equal(got, w.data) {
			t.Errorf("%s data mismatch: %q", w.name, got)
		}
	}
	if _, err := mr.NextPart(); err != io.EOF {
		t.Errorf("expected no more parts, got %v", err)
	}
}

func decodeTestBase64(t *testing.T, b []byte) []byte {
	t.Helper()
	out, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(string(b)), ""))
	if err != nil {
		t.Fatalf("base64: %v", err)
	}
	return out
}
