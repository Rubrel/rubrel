package content_test

import (
	"context"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/permission"
)

// Spec: F-USR-03: a refused attempt is written down for who made it; a log that cannot be written does
// not undo the refusal, and an anonymous request leaves no line.

type brokenLog struct{ lines []audit.Event }

func (b *brokenLog) Record(_ context.Context, e audit.Event) error {
	b.lines = append(b.lines, e)
	return errors.New("the log is down")
}

func TestARefusalIsRecordedForWhoMadeIt(t *testing.T) {
	log := &brokenLog{}
	service := content.NewService(nil, content.WithRefusalLog(log))
	service.Refused(t.Context(), "articles", "1", "entries.delete")
	if len(log.lines) != 0 {
		t.Fatalf("an anonymous request left %+v", log.lines)
	}
	caller := auth.WithPrincipal(t.Context(), auth.UserPrincipal("u1", permission.Compile()))
	service.Refused(caller, "articles", "1", "entries.delete")
	if len(log.lines) != 1 || log.lines[0].Action != "entries.delete" {
		t.Fatalf("lines = %+v", log.lines)
	}
}
