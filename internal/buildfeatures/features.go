package buildfeatures

import "strings"

var ProtocolRuntimeTags = []string{"with_utls", "with_grpc", "with_quic"}

// TagsArg returns the canonical Go build tag argument for protocol runtime builds.
func TagsArg() string {
	return strings.Join(ProtocolRuntimeTags, ",")
}

// Map returns the optional protocol features compiled into the current binary.
func Map() map[string]bool {
	return map[string]bool{
		"with_utls": WithUTLS,
		"with_grpc": WithGRPC,
		"with_quic": WithQUIC,
	}
}

// Summary returns a compact log-friendly feature string.
func Summary() string {
	parts := make([]string, 0, len(ProtocolRuntimeTags))
	features := Map()
	for _, tag := range ProtocolRuntimeTags {
		parts = append(parts, tag+"="+boolString(features[tag]))
	}
	return strings.Join(parts, " ")
}

// MissingRuntimeTags returns build tags that are strongly recommended for the
// embedded sing-box engine used by this application.
func MissingRuntimeTags() []string {
	var missing []string
	if !WithUTLS {
		missing = append(missing, "with_utls")
	}
	if !WithGRPC {
		missing = append(missing, "with_grpc")
	}
	if !WithQUIC {
		missing = append(missing, "with_quic")
	}
	return missing
}

func boolString(v bool) string {
	if v {
		return "true"
	}
	return "false"
}
