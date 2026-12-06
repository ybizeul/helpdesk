package email

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/helpdesk/backend/internal/models"
)

// startIMAP runs an in-memory IMAP server with the given folders.
func startIMAP(t *testing.T, folders ...string) models.EmailSettings {
	t.Helper()
	mem := imapmemserver.New()
	user := imapmemserver.NewUser("support", "secret")
	for _, f := range folders {
		if err := user.Create(f, nil); err != nil {
			t.Fatal(err)
		}
	}
	mem.AddUser(user)

	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return mem.NewSession(), nil, nil
		},
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapUIDPlus: {}},
		InsecureAuth: true,
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	return models.EmailSettings{IMAPHost: host, IMAPPort: port, IMAPUser: "support", IMAPPassword: "secret"}
}

func appendMail(t *testing.T, cfg models.EmailSettings, folder, messageID string, flags ...imap.Flag) {
	t.Helper()
	c, err := connect(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Login(cfg.IMAPUser, cfg.IMAPPassword).Wait(); err != nil {
		t.Fatal(err)
	}
	raw := fmt.Sprintf("From: a@example.com\r\nTo: b@example.com\r\nSubject: s\r\nMessage-ID: %s\r\n\r\nbody\r\n", messageID)
	cmd := c.Append(folder, int64(len(raw)), &imap.AppendOptions{Flags: flags})
	if _, err := cmd.Write([]byte(raw)); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}

// messageIDsIn lists the Message-IDs left in a folder, without angle brackets.
func messageIDsIn(t *testing.T, cfg models.EmailSettings, folder string) []string {
	t.Helper()
	c, err := connect(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Login(cfg.IMAPUser, cfg.IMAPPassword).Wait(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Select(folder, nil).Wait(); err != nil {
		t.Fatal(err)
	}
	data, err := c.Search(&imap.SearchCriteria{}, nil).Wait()
	if err != nil {
		t.Fatal(err)
	}
	if len(data.AllSeqNums()) == 0 {
		return nil
	}
	var seq imap.SeqSet
	seq.AddNum(data.AllSeqNums()...)
	msgs, err := c.Fetch(seq, &imap.FetchOptions{Envelope: true}).Collect()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, m := range msgs {
		ids = append(ids, m.Envelope.MessageID)
	}
	return ids
}

func TestPurgeMessages(t *testing.T) {
	cfg := startIMAP(t, "INBOX", "Trash", "Sent")
	cfg.DeletedMailbox = "Trash"
	cfg.SentMailbox = "Sent"

	appendMail(t, cfg, "INBOX", "<a@x>")
	appendMail(t, cfg, "INBOX", "<keep@x>")
	appendMail(t, cfg, "INBOX", "<flagged@x>", imap.FlagDeleted) // someone else's pending delete
	appendMail(t, cfg, "Trash", "<a@x>")
	appendMail(t, cfg, "Trash", "<keep@x>")
	appendMail(t, cfg, "Sent", "<reply@x>")
	appendMail(t, cfg, "Sent", "<keep@x>")

	// IDs may be given with or without angle brackets, and unknown ones are fine.
	n, err := PurgeMessages(context.Background(), cfg, []string{"a@x", "<reply@x>", "<unknown@x>"})
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("purged %d messages, want 3", n)
	}

	for folder, want := range map[string][]string{
		"INBOX": {"keep@x", "flagged@x"},
		"Trash": {"keep@x"},
		"Sent":  {"keep@x"},
	} {
		got := messageIDsIn(t, cfg, folder)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s holds %v, want %v", folder, got, want)
		}
	}

	// Repeating it finds nothing and is not an error.
	if n, err := PurgeMessages(context.Background(), cfg, []string{"a@x", "<reply@x>"}); err != nil || n != 0 {
		t.Errorf("second purge = %d, %v", n, err)
	}
}

func TestPurgeMessagesFailsOnMissingFolder(t *testing.T) {
	cfg := startIMAP(t, "INBOX")
	cfg.DeletedMailbox = "NoSuchFolder"
	appendMail(t, cfg, "INBOX", "<a@x>")

	if _, err := PurgeMessages(context.Background(), cfg, []string{"<a@x>"}); err == nil || !strings.Contains(err.Error(), "NoSuchFolder") {
		t.Fatalf("expected an error naming the folder, got %v", err)
	}
}

func TestPurgeMessagesWithoutIMAP(t *testing.T) {
	if n, err := PurgeMessages(context.Background(), models.EmailSettings{}, []string{"<a@x>"}); n != 0 || err != nil {
		t.Errorf("= %d, %v", n, err)
	}
}

func TestPurgeFolders(t *testing.T) {
	got := purgeFolders(models.EmailSettings{DeletedMailbox: "Trash", SentMailbox: "Trash"})
	if strings.Join(got, ",") != "INBOX,Trash" {
		t.Errorf("folders = %v", got)
	}
	got = purgeFolders(models.EmailSettings{IMAPMailbox: "Support", DeletedMailbox: "Trash", SentMailbox: "Sent"})
	if strings.Join(got, ",") != "Support,Trash,Sent" {
		t.Errorf("folders = %v", got)
	}
}
