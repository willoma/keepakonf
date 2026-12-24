// Package version exposes the release version, stamped at build time
// via -ldflags -X. The version: key in keepakonf.yaml and
// keepakonf --version both read it.
package version

// Version is the build-stamped release version — "dev" when the binary
// is built without stamping.
var Version = "dev"
