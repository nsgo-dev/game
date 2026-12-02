package admin

import (
	"slices"
	"strings"
)

// Permissions of the routes this package serves itself and of gameserver.Inspector. A service names its own as "<service>.<action>", such as "accounts.suspend" or "cloudsave.restore".
const (
	// PermAuditRead lets an operator read the audit log (GET /admin/v1/audit).
	PermAuditRead = "audit.read"
	// PermServerRead lets an operator read a game server's runtime, match, room and peer views (gameserver.Inspector) and run read-only server commands such as rooms and version.
	PermServerRead = "server.read"
	// PermServerPprof lets an operator take runtime profiles of a game server (gameserver.Inspector's /admin/v1/pprof/ routes).
	PermServerPprof = "server.pprof"
	// PermServerKick lets an operator disconnect a peer from a game server (the kick command).
	PermServerKick = "server.kick"
	// PermServerBroadcast lets an operator broadcast a message to connected peers (the broadcast command).
	PermServerBroadcast = "server.broadcast"
	// PermServerDrain lets an operator start an ordered server drain (the drain command).
	PermServerDrain = "server.drain"
	// PermServerReload lets an operator reload server data tables (the tables reload command).
	PermServerReload = "server.reload"
	// PermOperatorsRead lets an operator list the operators and roles of the operators file in force (GET /admin/v1/operators), without their password hashes.
	PermOperatorsRead = "operators.read"
	// PermOperatorsReadAuth also lists, with PermOperatorsRead, whether each operator signs in with a password and with TOTP. "*.read" does not grant it, so the viewer role cannot learn which operators lack a second factor.
	PermOperatorsReadAuth = "operators.read.auth"
	// PermHealthRead lets an operator read the service's readiness and metrics (GET /admin/v1/health).
	PermHealthRead = "health.read"
	// PermHealthReadDetail also answers, with PermHealthRead, why the service is not ready: the readiness check's error, which may name internal hosts. "*.read" does not grant it.
	PermHealthReadDetail = "health.read.detail"
)

// The built-in roles. operators.yaml may use them without defining them and may not redefine them.
const (
	// RoleViewer reads everything a "<service>.read" permission covers and changes nothing.
	RoleViewer = "viewer"
	// RoleSupport is a viewer that also handles support requests: suspend accounts and revoke their sessions, export an account's data, read and restore cloud saves, grant or debit economy balances, and send player inbox messages.
	RoleSupport = "support"
	// RoleModerator is a viewer that also acts on players' conduct: suspend accounts, revoke sessions, delete or hide leaderboard entries, and kick peers from a game server.
	RoleModerator = "moderator"
	// RoleOperator may do everything on the accounts, cloud save, economy, leaderboard, liveops and game server routes.
	RoleOperator = "operator"
	// RoleOwner may do everything, including what later services add.
	RoleOwner = "owner"
)

// builtinRoles are the permission patterns of the built-in roles.
var builtinRoles = map[string][]string{
	RoleViewer:    {"*.read"},
	RoleSupport:   {"*.read", "accounts.export", "accounts.revoke", "accounts.suspend", "cloudsave.read.payload", "cloudsave.restore", "economy.grant", "economy.debit", "liveops.inbox.send"},
	RoleModerator: {"*.read", "accounts.revoke", "accounts.suspend", "leaderboard.delete", "leaderboard.hide", PermServerKick},
	RoleOperator:  {"*.read", "accounts.*", "cloudsave.*", "economy.*", "leaderboard.*", "liveops.*", "server.*"},
	RoleOwner:     {"*"},
}

// BuiltinRoles returns the names of the built-in roles, from the least to the most powerful.
func BuiltinRoles() []string {
	return []string{RoleViewer, RoleSupport, RoleModerator, RoleOperator, RoleOwner}
}

// BuiltinRole returns the permission patterns of the built-in role name, and false when there is no such built-in role.
func BuiltinRole(name string) ([]string, bool) {
	p, ok := builtinRoles[name]
	return slices.Clone(p), ok
}

// Allows reports whether the permission pattern grants permission. A pattern is "*" (everything), "<service>.*" (every action of a service), "*.<action>" (one action of every service, so "*.read" grants "accounts.read" but not "cloudsave.read.payload") or an exact permission.
func Allows(pattern, permission string) bool {
	if pattern == "*" || pattern == permission {
		return true
	}
	ps, pa, ok := strings.Cut(pattern, ".")
	if !ok {
		return false
	}
	service, action, ok := strings.Cut(permission, ".")
	if !ok {
		return false
	}
	return (ps == "*" || ps == service) && (pa == "*" || pa == action)
}

// validPermission reports whether p is a "<service>.<action>" permission: a service of a-z, 0-9, '_' and '-' starting with a letter, and an action of the same characters and '.', not starting or ending with '.'.
func validPermission(p string) bool {
	service, action, ok := strings.Cut(p, ".")
	return ok && validWord(service, false) && validWord(action, true)
}

// validPattern reports whether p is a permission pattern Allows understands.
func validPattern(p string) bool {
	if p == "*" {
		return true
	}
	service, action, ok := strings.Cut(p, ".")
	if !ok {
		return false
	}
	return (service == "*" || validWord(service, false)) && (action == "*" || validWord(action, true))
}

func validWord(s string, dots bool) bool {
	if s == "" || len(s) > 64 || s[0] < 'a' || s[0] > 'z' || s[len(s)-1] == '.' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '_', c == '-':
		case c == '.' && dots && s[i-1] != '.':
		default:
			return false
		}
	}
	return true
}

// Principal is an authenticated operator: who it is and what it may do.
type Principal struct {
	// Operator is the operator's ID in operators.yaml.
	Operator string `json:"operator"`
	// Role is the operator's role.
	Role string `json:"role"`
	// Permissions are the permission patterns the role grants.
	Permissions []string `json:"permissions"`
	// Via is how the request authenticated: "session" or "token".
	Via string `json:"via"`
}

// Actor is the principal as an audit.Record names it: "op:" and the operator's ID.
func (p *Principal) Actor() string {
	if p == nil {
		return ""
	}
	return "op:" + p.Operator
}

// Can reports whether one of the principal's patterns grants permission. A nil principal can do nothing.
func (p *Principal) Can(permission string) bool {
	if p == nil {
		return false
	}
	for _, pat := range p.Permissions {
		if Allows(pat, permission) {
			return true
		}
	}
	return false
}
