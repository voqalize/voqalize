package host

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
)

// CallInfo says which call a brain is serving, and for whom.
type CallInfo struct {
	// SessionID is the call's whole session id.
	SessionID string
	// AgentID is voqalize.Identity's; "" with Config.AllowUnverified.
	AgentID string
	// OrganizationID is the organization_id claim of the call's token. "" means
	// the token has none, or one that is not a string: what to do then is the
	// brain's to decide. With Config.AllowUnverified it is only what the token
	// says, and "" without a token that can be read.
	OrganizationID string
}

type callInfoKey struct{}

// CallFrom returns the call ctx belongs to: the ctx given to [Brain.New], that of
// any hook, and any ctx made from one of them. It returns false for every other
// ctx, such as a request's to one of [Brain.Routes].
func CallFrom(ctx context.Context) (CallInfo, bool) {
	info, ok := ctx.Value(callInfoKey{}).(*CallInfo)
	if !ok {
		return CallInfo{}, false
	}
	return *info, true
}

// WithCall returns a ctx for which [CallFrom] returns info: for a test of one
// brain without a server.
func WithCall(ctx context.Context, info CallInfo) context.Context {
	return context.WithValue(ctx, callInfoKey{}, &info)
}

// organizationOf reads the organization_id claim from an Authorization header.
// It checks nothing: call it only once the SDK has verified the same header. The
// SDK hands on the agent id and no other claim. Verifying again to get at them
// could refuse a token that has expired since the first time.
func organizationOf(header string) string {
	parts := strings.Split(header, ".") // "Bearer " stays with the first
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return ""
	}
	// A map, for a struct would also take the name in another case.
	var claims map[string]json.RawMessage
	if json.Unmarshal(payload, &claims) != nil {
		return ""
	}
	var organization string
	if json.Unmarshal(claims["organization_id"], &organization) != nil {
		return ""
	}
	return organization
}
