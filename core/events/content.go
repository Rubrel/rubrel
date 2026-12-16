package events

import "github.com/rubrel/rubrel/core/content"

// ContentChanged tells that a write of the content service has committed: what caches, search and
// webhooks react to (ADR 0012, ADR 0077).
var ContentChanged = Declare[content.Change]("content.changed", "Content has changed and the change is committed.")
