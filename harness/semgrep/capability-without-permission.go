package fixtures

import "github.com/rubrel/rubrel/core/capability"

type in struct{}

type out struct{}

func capabilityFixtures() {
	// ruleid: capability-without-permission
	capability.New[in, out]("entries.createDraft", "")
	// ruleid: capability-without-permission
	capability.New[in, out]("entries.createDraft", " ")
	// ok: capability-without-permission
	capability.New[in, out]("entries.createDraft", "entries.create")
}
