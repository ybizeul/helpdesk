package email

import (
	"context"
	"fmt"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/helpdesk/backend/internal/models"
)

// purgeFolders lists the folders that can hold a copy of a case's mail: the
// inbox it was fetched from, the Deleted folder it is moved to, and the Sent
// folder that keeps the replies. Each appears once.
func purgeFolders(cfg models.EmailSettings) []string {
	inbox := cfg.IMAPMailbox
	if inbox == "" {
		inbox = "INBOX"
	}
	var folders []string
	seen := map[string]bool{}
	for _, f := range []string{inbox, cfg.DeletedMailbox, cfg.SentMailbox} {
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		folders = append(folders, f)
	}
	return folders
}

// PurgeMessages permanently deletes the emails with the given Message-IDs from
// the inbox, Deleted and Sent folders of a mailbox. Unlike
// MoveToDeletedMailbox, nothing is kept: the messages are flagged and expunged.
// It returns how many messages were removed. A message that is not found is
// not an error, so the call can be repeated after a failure.
//
// A folder that cannot be opened is an error, not something to skip: the caller
// is erasing personal data and must know it did not reach the whole mailbox.
func PurgeMessages(ctx context.Context, cfg models.EmailSettings, messageIDs []string) (int, error) {
	if cfg.IMAPHost == "" || len(messageIDs) == 0 {
		return 0, nil
	}

	total := 0
	err := withIMAPRetry(ctx, func() error {
		// A retry starts again from the first folder, so count afresh.
		total = 0

		c, err := connect(cfg)
		if err != nil {
			return fmt.Errorf("imap connect for purge: %w", err)
		}
		defer c.Close()

		if err := c.Login(cfg.IMAPUser, cfg.IMAPPassword).Wait(); err != nil {
			return fmt.Errorf("imap login for purge: %w", err)
		}

		for _, folder := range purgeFolders(cfg) {
			n, err := purgeFolder(c, folder, messageIDs)
			if err != nil {
				return err
			}
			total += n
		}
		return nil
	})
	return total, err
}

func purgeFolder(c *imapclient.Client, folder string, messageIDs []string) (int, error) {
	if _, err := c.Select(folder, nil).Wait(); err != nil {
		return 0, fmt.Errorf("imap select %s: %w", folder, err)
	}

	var uids []imap.UID
	for _, mid := range messageIDs {
		if !strings.HasPrefix(mid, "<") {
			mid = "<" + mid + ">"
		}
		data, err := c.UIDSearch(&imap.SearchCriteria{
			Header: []imap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: mid}},
		}, nil).Wait()
		if err != nil {
			return 0, fmt.Errorf("imap search in %s: %w", folder, err)
		}
		uids = append(uids, data.AllUIDs()...)
	}
	if len(uids) == 0 {
		return 0, nil
	}
	uidSet := imap.UIDSetNum(uids...)

	flag := c.Store(uidSet, &imap.StoreFlags{
		Op:     imap.StoreFlagsAdd,
		Silent: true,
		Flags:  []imap.Flag{imap.FlagDeleted},
	}, nil)
	if err := flag.Close(); err != nil {
		return 0, fmt.Errorf("imap flag deleted in %s: %w", folder, err)
	}

	// UID EXPUNGE removes only our messages. Without it, EXPUNGE also removes
	// whatever else the account has already flagged as deleted in the folder.
	var expunge *imapclient.ExpungeCommand
	if caps := c.Caps(); caps.Has(imap.CapUIDPlus) || caps.Has(imap.CapIMAP4rev2) {
		expunge = c.UIDExpunge(uidSet)
	} else {
		expunge = c.Expunge()
	}
	for expunge.Next() != 0 {
	}
	if err := expunge.Close(); err != nil {
		return 0, fmt.Errorf("imap expunge in %s: %w", folder, err)
	}
	return len(uids), nil
}
