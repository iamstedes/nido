package desk

import (
	"strings"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// Config is the "desk" block of the daemon's config.json. Every field is
// optional; zero values take the defaults below.
type Config struct {
	// PermissionWaitSeconds: how long a permission request waits for the
	// deck before the tool's own dialog takes over (D5; default 45).
	PermissionWaitSeconds int `json:"permissionWaitSeconds,omitempty"`
	// SubagentKeepSeconds: how long a finished subagent shows as completed
	// before it turns idle (default 300).
	SubagentKeepSeconds int `json:"subagentKeepSeconds,omitempty"`
	// CompletedKeepSeconds: how long a parent whose task finished shows as
	// completed when nobody looks at it (default 600). Asking for its focus
	// target counts as looking.
	CompletedKeepSeconds int `json:"completedKeepSeconds,omitempty"`
	// EndedKeepSeconds: how long an ended session stays in the tree
	// (default 600).
	EndedKeepSeconds int `json:"endedKeepSeconds,omitempty"`
	// QuietDropHours: a session with no event for this long leaves the tree
	// (default 24).
	QuietDropHours float64 `json:"quietDropHours,omitempty"`
	// Roles maps an agent type to a role (explore, coder, reviewer, planner,
	// generic), on top of the built-in map (D8). Keys ignore case.
	Roles map[string]string `json:"roles,omitempty"`
	// Prices overrides model prices, in USD per million tokens, by model id.
	Prices map[string]Price `json:"prices,omitempty"`
}

// Price is one model's list price, USD per million tokens.
type Price struct {
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheRead  float64 `json:"cacheRead"`
	CacheWrite float64 `json:"cacheWrite"`
}

func seconds(n, def int) time.Duration {
	if n <= 0 {
		n = def
	}
	return time.Duration(n) * time.Second
}

func (c Config) permissionWait() time.Duration { return seconds(c.PermissionWaitSeconds, 45) }
func (c Config) subagentKeep() time.Duration   { return seconds(c.SubagentKeepSeconds, 300) }
func (c Config) completedKeep() time.Duration  { return seconds(c.CompletedKeepSeconds, 600) }
func (c Config) endedKeep() time.Duration      { return seconds(c.EndedKeepSeconds, 600) }
func (c Config) quietDrop() time.Duration {
	h := c.QuietDropHours
	if h <= 0 {
		h = 24
	}
	return time.Duration(h * float64(time.Hour))
}

// builtinRoles is the default agent type → role map (D8).
var builtinRoles = map[string]string{
	"explore":          api.RoleExplore,
	"explorer":         api.RoleExplore,
	"general-purpose":  api.RoleCoder,
	"coder":            api.RoleCoder,
	"worker":           api.RoleCoder,
	"code-reviewer":    api.RoleReviewer,
	"reviewer":         api.RoleReviewer,
	"plan":             api.RolePlanner,
	"planner":          api.RolePlanner,
	"statusline-setup": api.RoleGeneric,
}

// roleOf is the avatar role of an agent type.
func (c Config) roleOf(agentType string) string {
	t := strings.ToLower(strings.TrimSpace(agentType))
	for k, v := range c.Roles {
		if strings.ToLower(k) == t && validRole(v) {
			return v
		}
	}
	if r, ok := builtinRoles[t]; ok {
		return r
	}
	switch {
	case strings.Contains(t, "review"):
		return api.RoleReviewer
	case strings.Contains(t, "explor") || strings.Contains(t, "search") || strings.Contains(t, "research"):
		return api.RoleExplore
	case strings.Contains(t, "plan") || strings.Contains(t, "architect"):
		return api.RolePlanner
	case strings.Contains(t, "code") || strings.Contains(t, "implement") || strings.Contains(t, "engineer"):
		return api.RoleCoder
	}
	return api.RoleGeneric
}

func validRole(r string) bool {
	switch r {
	case api.RoleExplore, api.RoleCoder, api.RoleReviewer, api.RolePlanner, api.RoleGeneric:
		return true
	}
	return false
}
