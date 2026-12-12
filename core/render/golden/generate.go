package golden

// The goldens are what the React engine renders: make generate runs this, and the generate-check gate
// fails when they are stale. It needs Node and the demo theme's server bundle (make theme-server).
//
//go:generate go test -count=1 -run ^TestRegenerate$ . -args -regenerate
