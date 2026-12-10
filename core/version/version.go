// Package version exposes the build version of Lettrine.
package version

// version is overridden at link time: -ldflags "-X github.com/rubee/lettrine/core/version.version=v1.2.3".
var version = "dev"

// String returns the version Lettrine was built with.
func String() string {
	return version
}
