// Package version exposes the build version of Rubrel.
package version

// version is overridden at link time: -ldflags "-X github.com/rubrel/rubrel/core/version.version=v1.2.3".
var version = "dev"

// String returns the version Rubrel was built with.
func String() string {
	return version
}
