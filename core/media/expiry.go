package media

import (
	"context"
	"encoding/json"
	"time"

	"github.com/rubrel/rubrel/core/audit"
)

// ExpiryNotice is how long before the right to use a file ends the library warns (F-MED-06).
const ExpiryNotice = 30 * 24 * time.Hour

// What Rights says of a file whose right to use it is ending.
const (
	RightsExpiring = "expiring"
	RightsExpired  = "expired"
)

// Rights is RightsExpired once the right to use the file has ended, RightsExpiring within ExpiryNotice of
// its end, and "" otherwise.
func (a Asset) Rights(now time.Time) string {
	switch {
	case a.ExpiresOn == nil:
		return ""
	case a.ExpiresOn.Before(now):
		return RightsExpired
	case a.ExpiresOn.Before(now.Add(ExpiryNotice)):
		return RightsExpiring
	}
	return ""
}

// AlertInterval is how often the server looks for rights that are ending.
const AlertInterval = time.Hour

// alertBatch bounds how many files one transaction marks.
const alertBatch = 100

// AlertExpiring records an alert for every file whose rights have ended or end within ExpiryNotice and
// that has not been alerted for that date: an audit line, then the "assets.rights_expiring" action that
// webhooks forward. Each file is claimed in the database, so several instances may run this and a restart
// sends nothing twice (ADR 0090).
func (s *Service) AlertExpiring(ctx context.Context) error {
	before := s.now().Add(ExpiryNotice)
	for {
		ids, err := s.repo.ClaimExpiring(ctx, before, alertBatch, alertEvent(ctx))
		if err != nil {
			return err
		}
		for _, id := range ids {
			s.did("assets.rights_expiring", id)
		}
		if len(ids) < alertBatch {
			return nil
		}
	}
}

// alertEvent is the audit line of an alert, completed by the repository with the file's ID.
func alertEvent(ctx context.Context) audit.Event {
	e := audit.New(ctx, audit.Actor{Kind: audit.User, ID: "system"}, "assets.rights_expiring", "assets/")
	e.Detail = json.RawMessage(`{}`)
	return e
}
