package api

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
)

func TestSanitizeAttachmentFilename(t *testing.T) {
	cases := map[string]string{
		"report.pdf":            "report.pdf",
		"../../etc/passwd":      "passwd",
		`C:\Users\me\notes.txt`: "notes.txt",
		"bad\r\nname.txt":       "badname.txt",
		"":                      "attachment",
		"..":                    "..",
		"/":                     "attachment",
		"  spaced name.doc  ":   "spaced name.doc",
		"résumé ✓.txt":          "résumé ✓.txt",
	}
	for in, want := range cases {
		if got := sanitizeAttachmentFilename(in); got != want {
			t.Errorf("sanitize(%q) = %q, want %q", in, got, want)
		}
	}

	long := strings.Repeat("é", 200) + ".pdf"
	got := sanitizeAttachmentFilename(long)
	if len(got) > maxReplyFilenameBytes {
		t.Errorf("long name not truncated: %d bytes", len(got))
	}
	if !strings.HasSuffix(got, ".pdf") || strings.ContainsRune(got, '\uFFFD') {
		t.Errorf("long name should keep its extension and valid UTF-8: %q", got)
	}
}

func TestResolveAttachmentContentType(t *testing.T) {
	if got := resolveAttachmentContentType("application/pdf", nil); got != "application/pdf" {
		t.Errorf("declared type should be kept, got %s", got)
	}
	if got := resolveAttachmentContentType("", []byte("%PDF-1.4 hello")); got != "application/pdf" {
		t.Errorf("empty type should be sniffed, got %s", got)
	}
	if got := resolveAttachmentContentType("garbage", []byte("plain text")); !strings.HasPrefix(got, "text/plain") {
		t.Errorf("invalid type should be sniffed, got %s", got)
	}
}

func buildMultipartReply(t *testing.T, message string, files map[string][]byte) (*http.Request, *httptest.ResponseRecorder) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := mw.WriteField("message", message); err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", `form-data; name="files"; filename="`+name+`"`)
		h.Set("Content-Type", "application/pdf")
		part, err := mw.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		part.Write(data)
	}
	mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tickets/x/reply", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req, httptest.NewRecorder()
}

func TestReadReplyRequestJSON(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"body":"hi","html":"<p>hi</p>","attachments":[{"attachment_id":"deadbeef"}]}`))
	req.Header.Set("Content-Type", "application/json")
	msg, uploads, err := readReplyRequest(httptest.NewRecorder(), req)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Body != "hi" || len(uploads) != 0 {
		t.Errorf("unexpected result: %+v %d", msg, len(uploads))
	}
	if len(msg.Attachments) != 0 {
		t.Errorf("attachments referenced from JSON must be dropped, got %+v", msg.Attachments)
	}
}

func TestReadReplyRequestMultipart(t *testing.T) {
	req, rec := buildMultipartReply(t, `{"body":"see file","html":"<p>see file</p>"}`, map[string][]byte{
		"../a.pdf":  []byte("%PDF-1.4 data"),
		"empty.txt": nil,
	})
	msg, uploads, err := readReplyRequest(rec, req)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Body != "see file" {
		t.Errorf("message not parsed: %+v", msg)
	}
	if len(uploads) != 1 || uploads[0].Filename != "a.pdf" || string(uploads[0].Data) != "%PDF-1.4 data" {
		t.Errorf("unexpected uploads: %+v", uploads)
	}
}

func TestReadReplyRequestRejectsLimits(t *testing.T) {
	big := make([]byte, maxReplyAttachmentSize+1)
	req, rec := buildMultipartReply(t, `{"body":"x"}`, map[string][]byte{"big.bin": big})
	if _, _, err := readReplyRequest(rec, req); err == nil || err.Status != http.StatusRequestEntityTooLarge {
		t.Errorf("expected 413 for oversized file, got %+v", err)
	}

	files := map[string][]byte{}
	for i := 0; i <= maxReplyAttachments; i++ {
		files[string(rune('a'+i))+".txt"] = []byte("x")
	}
	req, rec = buildMultipartReply(t, `{"body":"x"}`, files)
	if _, _, err := readReplyRequest(rec, req); err == nil || err.Code != "TOO_MANY_ATTACHMENTS" {
		t.Errorf("expected too many attachments, got %+v", err)
	}

	req, rec = buildMultipartReply(t, `not json`, nil)
	if _, _, err := readReplyRequest(rec, req); err == nil || err.Code != "INVALID_JSON" {
		t.Errorf("expected invalid json, got %+v", err)
	}
}
