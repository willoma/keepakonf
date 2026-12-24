// Package version exposes the release version, stamped at build time
// via -ldflags -X. The version: key in keepakonf.yaml and
// keepakonf --version both read it.
package version

import (
	"strconv"
	"strings"
)

// Version is the build-stamped release version — "dev" when the binary
// is built without stamping.
//
//nolint:gochecknoglobals // -ldflags -X can only stamp a package-level var
var Version = "dev"

// Newer reports whether cfg stamps a keepakonf version strictly newer
// than bin. Both must be dotted triples of numbers ("1.2.3") — anything
// else ("dev", "v1.2.3", "1.2") never compares newer, matching the Rust
// version_newer.
func Newer(cfg, bin string) bool {
	cfgV, okCfg := parseTriple(cfg)
	binV, okBin := parseTriple(bin)

	if !okCfg || !okBin {
		return false
	}

	return cfgV[0] > binV[0] ||
		(cfgV[0] == binV[0] && cfgV[1] > binV[1]) ||
		(cfgV[0] == binV[0] && cfgV[1] == binV[1] && cfgV[2] > binV[2])
}

// parseTriple splits a trimmed "x.y.z" into its three numeric parts;
// extra dotted segments are ignored, as in the Rust version.
func parseTriple(v string) ([3]uint64, bool) {
	var out [3]uint64

	parts := strings.Split(strings.TrimSpace(v), ".")
	if len(parts) < 3 {
		return out, false
	}

	for i := range 3 {
		n, err := strconv.ParseUint(parts[i], 10, 64)
		if err != nil {
			return out, false
		}

		out[i] = n
	}

	return out, true
}
