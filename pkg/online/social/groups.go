package social

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// Group limits that do not depend on Config.
const (
	// MaxGroupNameLength is the most characters a group name may hold, and the ceiling of Config.GroupNameMaxLength.
	MaxGroupNameLength = 64
	// MaxGroupDescriptionLength is the most characters a group description may hold.
	MaxGroupDescriptionLength = 1024
	// MaxGroupAvatarURLLength is the longest avatar URL, in bytes.
	MaxGroupAvatarURLLength = 512
	// MaxGroupLangLength is the longest language tag, in bytes.
	MaxGroupLangLength = 35
	// MaxGroupMetadataBytes is the largest metadata document, in bytes of JSON.
	MaxGroupMetadataBytes = 16 << 10
	// MaxGroupPageLimit is the largest page ListGroups and Members return in one call.
	MaxGroupPageLimit = 100
	// DefaultGroupPageLimit is the page size ListGroups and Members use when limit is zero.
	DefaultGroupPageLimit = 50
	// MaxGroupIDLength is the longest group ID, in bytes.
	MaxGroupIDLength = 64
)

// Errors returned by group calls.
var (
	// ErrGroupNotFound is returned for a group ID no group has.
	ErrGroupNotFound = errors.New("social: group not found")
	// ErrGroupPermission is returned when the acting account's role does not allow the call.
	ErrGroupPermission = errors.New("social: permission denied")
	// ErrGroupBanned is returned when a banned account joins, requests or leaves a group.
	ErrGroupBanned = errors.New("social: account banned")
	// ErrGroupFull is returned when a join or accept would pass the group's MaxMembers.
	ErrGroupFull = errors.New("social: group full")
	// ErrLastOwner is returned when the last owner of a group would leave, be demoted, kicked or banned.
	ErrLastOwner = errors.New("social: last owner")
	// ErrNotMember is returned when the target holds no role the call changes: promoting or demoting an account that is not an owner, admin or member, or accepting one that has not requested to join.
	ErrNotMember = errors.New("social: not a member")
	// ErrGroupNameTaken is returned when another group holds the same name, compared case-folded.
	ErrGroupNameTaken = errors.New("social: group name taken")
	// ErrInvalidGroup is returned for a group field outside its rules: a name of the wrong length or with control characters, an over-long description or avatar URL, a malformed language tag, invalid metadata, or a member limit below 1 or above what the caller may set.
	ErrInvalidGroup = errors.New("social: invalid group")
)

// Role is an account's standing in a group. Owners, admins and members belong to it; Requested waits for a closed group to accept it; Banned can neither join nor request.
type Role string

const (
	Owner     Role = "owner"
	Admin     Role = "admin"
	Member    Role = "member"
	Requested Role = "requested"
	Banned    Role = "banned"
)

// Valid reports whether r is one of the defined roles.
func (r Role) Valid() bool {
	switch r {
	case Owner, Admin, Member, Requested, Banned:
		return true
	}
	return false
}

// Belongs reports whether r is Owner, Admin or Member, the roles MaxMembers counts.
func (r Role) Belongs() bool { return r == Owner || r == Admin || r == Member }

func (r Role) rank() int {
	switch r {
	case Owner:
		return 3
	case Admin:
		return 2
	case Member, Requested:
		return 1
	}
	return 0
}

// Group is a named group of accounts that outlives a session, such as a clan or guild.
type Group struct {
	// ID identifies the group; the service assigns it.
	ID string `json:"id"`
	// Name is unique among groups when case-folded.
	Name string `json:"name"`
	// Description is free text shown with the group.
	Description string `json:"description,omitempty"`
	// AvatarURL is an http or https URL of the group's picture.
	AvatarURL string `json:"avatarUrl,omitempty"`
	// Lang is the group's BCP 47 language tag in canonical form, such as "en" or "pt-BR".
	Lang string `json:"lang,omitempty"`
	// Open admits accounts that join directly; a closed group turns joins into requests.
	Open bool `json:"open"`
	// MaxMembers caps the owners, admins and members, never the requests.
	MaxMembers int `json:"maxMembers"`
	// Members counts the owners, admins and members.
	Members int `json:"members"`
	// Metadata is JSON only server code writes.
	Metadata json.RawMessage `json:"metadata,omitempty"`
	// Created is when the group was created, in UTC.
	Created time.Time `json:"created"`
}

// GroupUpdate holds the fields UpdateGroup changes; a nil field keeps its value.
type GroupUpdate struct {
	Name        *string          `json:"name,omitempty"`
	Description *string          `json:"description,omitempty"`
	AvatarURL   *string          `json:"avatarUrl,omitempty"`
	Lang        *string          `json:"lang,omitempty"`
	Open        *bool            `json:"open,omitempty"`
	MaxMembers  *int             `json:"maxMembers,omitempty"`
	Metadata    *json.RawMessage `json:"-"`
}

// ApplyGroupUpdate returns g with u's non-nil fields set, for GroupStore implementations.
func ApplyGroupUpdate(g Group, u GroupUpdate) Group {
	if u.Name != nil {
		g.Name = *u.Name
	}
	if u.Description != nil {
		g.Description = *u.Description
	}
	if u.AvatarURL != nil {
		g.AvatarURL = *u.AvatarURL
	}
	if u.Lang != nil {
		g.Lang = *u.Lang
	}
	if u.Open != nil {
		g.Open = *u.Open
	}
	if u.MaxMembers != nil {
		g.MaxMembers = *u.MaxMembers
	}
	if u.Metadata != nil {
		g.Metadata = *u.Metadata
	}
	return g
}

// GroupMember is an account's role in a group and when it last changed.
type GroupMember struct {
	Account string    `json:"account"`
	Role    Role      `json:"role"`
	Updated time.Time `json:"updated"`
}

// Membership is a group an account belongs to or has requested, with its role there.
type Membership struct {
	Group Group `json:"group"`
	Role  Role  `json:"role"`
}

// GroupPage is one page of ListGroups, ordered by case-folded name.
type GroupPage struct {
	Groups []Group `json:"groups"`
	// Next is the cursor of the next page, empty on the last.
	Next string `json:"next,omitempty"`
}

// MemberPage is one page of Members, ordered by account in byte order.
type MemberPage struct {
	Members []GroupMember `json:"members"`
	// Next is the cursor of the next page, empty on the last.
	Next string `json:"next,omitempty"`
}

// GroupFilter narrows ListGroups; a zero field matches every group.
type GroupFilter struct {
	// NamePrefix matches groups whose case-folded name starts with its case-folded form.
	NamePrefix string
	// Lang matches groups with this language tag.
	Lang string
	// Open, when set, matches open (true) or closed (false) groups.
	Open *bool
	// MinMembers and MaxMembers, when positive, bound the group's member count.
	MinMembers, MaxMembers int
}

// MemberOp names a change to an account's role in a group.
type MemberOp string

const (
	OpJoin    MemberOp = "join"
	OpLeave   MemberOp = "leave"
	OpAccept  MemberOp = "accept"
	OpKick    MemberOp = "kick"
	OpBan     MemberOp = "ban"
	OpUnban   MemberOp = "unban"
	OpPromote MemberOp = "promote"
	OpDemote  MemberOp = "demote"
)

// MemberChange is one membership call: Actor applies Op to Target in Group. An empty Actor is server code, which passes every role check but not the invariants: the last owner, bans, MaxMembers and the per-account group limit.
type MemberChange struct {
	Group  string
	Op     MemberOp
	Actor  string
	Target string
}

// MemberState is what DecideMember reads, as a GroupStore reads it inside the call's transaction.
type MemberState struct {
	// Open and MaxMembers are the group's.
	Open       bool
	MaxMembers int
	// Members counts the group's owners, admins and members; Owners counts its owners.
	Members, Owners int
	// Actor and Target are the two accounts' roles, empty for an account outside the group.
	Actor, Target Role
	// TargetGroups counts the groups Target is an owner, admin or member of or has requested.
	TargetGroups int
	// MaxGroupsPerAccount, when positive, caps TargetGroups for a join.
	MaxGroupsPerAccount int
}

// DecideMember applies the group role rules to one change and returns Target's new role, empty to remove it from the group. A result equal to st.Target changes nothing. Every GroupStore decides through it, so memory and SQL stores enforce the same rules:
//
//   - Join makes an account a member of an open group, or of any group for server code, and a request in a closed one; it keeps the role of an account already in the group and refuses a banned one.
//   - Leave removes the account or withdraws its request; a banned account stays banned, and the last owner cannot leave.
//   - Accept turns a request into a member, for owners and admins.
//   - Kick removes, and Ban bans, an account the actor outranks: owners remove admins, members and requests, admins remove members and requests. Only server code removes an owner. Ban also bans accounts outside the group.
//   - Unban lifts a ban, for owners and admins.
//   - Promote makes a member an admin, for owners and admins, and an admin an owner, for owners.
//   - Demote makes an owner an admin, for owners, and an admin a member, for owners or the admin itself.
//
// MaxMembers counts owners, admins and members; the per-account group limit counts requests too.
func DecideMember(ch MemberChange, st MemberState) (Role, error) {
	server := ch.Actor == ""
	self := ch.Actor == ch.Target
	actor := st.Actor
	target := st.Target
	full := st.MaxMembers > 0 && st.Members >= st.MaxMembers
	switch ch.Op {
	case OpJoin:
		if !server && !self {
			return target, ErrGroupPermission
		}
		switch target {
		case Banned:
			return target, ErrGroupBanned
		case Owner, Admin, Member, Requested:
			return target, nil
		}
		if st.MaxGroupsPerAccount > 0 && st.TargetGroups >= st.MaxGroupsPerAccount {
			return target, ErrLimit
		}
		if !st.Open && !server {
			return Requested, nil
		}
		if full {
			return target, ErrGroupFull
		}
		return Member, nil
	case OpLeave:
		if !server && !self {
			return target, ErrGroupPermission
		}
		switch target {
		case Banned:
			return target, ErrGroupBanned
		case Owner:
			if st.Owners <= 1 {
				return target, ErrLastOwner
			}
		}
		return "", nil
	case OpAccept:
		if !server && actor.rank() < 2 {
			return target, ErrGroupPermission
		}
		switch target {
		case Owner, Admin, Member:
			return target, nil
		case Requested:
			if full {
				return target, ErrGroupFull
			}
			return Member, nil
		}
		return target, ErrNotMember
	case OpKick, OpBan:
		if !server && actor.rank() < 2 {
			return target, ErrGroupPermission
		}
		if target == Banned {
			return target, nil
		}
		if target != "" && !server && actor.rank() <= target.rank() {
			return target, ErrGroupPermission
		}
		if target == Owner && st.Owners <= 1 {
			return target, ErrLastOwner
		}
		if ch.Op == OpBan {
			return Banned, nil
		}
		return "", nil
	case OpUnban:
		if !server && actor.rank() < 2 {
			return target, ErrGroupPermission
		}
		if target == Banned {
			return "", nil
		}
		return target, nil
	case OpPromote:
		switch target {
		case Member:
			if !server && actor.rank() < 2 {
				return target, ErrGroupPermission
			}
			return Admin, nil
		case Admin, Owner:
			if !server && actor != Owner {
				return target, ErrGroupPermission
			}
			return Owner, nil
		}
		if !server && actor.rank() < 2 {
			return target, ErrGroupPermission
		}
		return target, ErrNotMember
	case OpDemote:
		switch target {
		case Owner:
			if !server && actor != Owner {
				return target, ErrGroupPermission
			}
			if st.Owners <= 1 {
				return target, ErrLastOwner
			}
			return Admin, nil
		case Admin:
			if !server && actor != Owner && !self {
				return target, ErrGroupPermission
			}
			return Member, nil
		case Member:
			if !server && actor.rank() < 2 && !self {
				return target, ErrGroupPermission
			}
			return Member, nil
		}
		if !server && actor.rank() < 2 {
			return target, ErrGroupPermission
		}
		return target, ErrNotMember
	}
	return target, ErrInvalidQuery
}

// GroupStore persists groups and their members. Implementations must be safe for concurrent use and run each call in one transaction that serializes it with every other call on the same group, and every join or create by the same account, so concurrent leaves never remove the last owner and limits are never overshot. Every membership change decides through DecideMember. Package storetest checks a GroupStore against this contract with RunGroups.
type GroupStore interface {
	// CreateGroup stores g, whose ID, Name, MaxMembers and Created the caller sets and has validated, with owner as its only Owner. It returns ErrGroupNameTaken when another group's name has the same GroupNameKey, and ErrLimit when owner already belongs to or has requested maxGroupsPerAccount groups (when positive).
	CreateGroup(ctx context.Context, g Group, owner string, maxGroupsPerAccount int) (Group, error)
	// UpdateGroup applies u to group id when actor is one of its owners or admins, or is empty (server code). It returns ErrGroupNotFound, ErrGroupPermission or ErrGroupNameTaken.
	UpdateGroup(ctx context.Context, id, actor string, u GroupUpdate) (Group, error)
	// DeleteGroup removes group id and all its members, requests and bans when actor is one of its owners or is empty. It returns ErrGroupNotFound or ErrGroupPermission.
	DeleteGroup(ctx context.Context, id, actor string) error
	// Group returns group id, or ErrGroupNotFound.
	Group(ctx context.Context, id string) (Group, error)
	// ChangeMember applies ch through DecideMember and returns the target's role before and after it, empty outside the group; on an error after is before. A changed role is stamped with now. It returns ErrGroupNotFound for a missing group.
	ChangeMember(ctx context.Context, ch MemberChange, maxGroupsPerAccount int, now time.Time) (before, after Role, err error)
	// Member returns account's role in group id and whether it has one.
	Member(ctx context.Context, id, account string) (GroupMember, bool, error)
	// Members returns up to limit (1 to MaxGroupPageLimit) accounts of group id holding role, or its owners, admins and members when role is empty, with Account strictly after cursor, ordered by Account in byte order. It returns ErrGroupNotFound for a missing group.
	Members(ctx context.Context, id string, role Role, cursor string, limit int) (MemberPage, error)
	// GroupsOf returns the groups account is an owner, admin or member of or has requested, ordered by group ID.
	GroupsOf(ctx context.Context, account string) ([]Membership, error)
	// ListGroups returns up to limit (1 to MaxGroupPageLimit) groups matching f whose GroupNameKey is strictly after cursor, ordered by GroupNameKey in byte order.
	ListGroups(ctx context.Context, f GroupFilter, cursor string, limit int) (GroupPage, error)
}

var caseFolder = cases.Fold()

// GroupNameKey returns the form of name that must be unique among groups and that ListGroups orders and matches prefixes on: trimmed, NFKC-normalized and case-folded.
func GroupNameKey(name string) string {
	return caseFolder.String(norm.NFKC.String(strings.TrimSpace(name)))
}

// validGroupText reports whether s is valid UTF-8 of at most max characters with no control characters other than newlines when multiline.
func validGroupText(s string, max int, multiline bool) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > max {
		return false
	}
	for _, r := range s {
		if multiline && r == '\n' {
			continue
		}
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// ValidGroupID reports whether id has the form group IDs take: 1 to MaxGroupIDLength ASCII letters, digits, '-' or '_'.
func ValidGroupID(id string) bool {
	if id == "" || len(id) > MaxGroupIDLength {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

type serverKey struct{}

// AsServer returns a context under which the Service's group calls run as server code: they pass every role check, so game code can add members, kick or rename without acting as an owner. Invariants still hold: the last owner, bans, MaxMembers and the per-account group limit. HTTP handlers never run as server code.
func AsServer(ctx context.Context) context.Context {
	return context.WithValue(ctx, serverKey{}, true)
}

// IsServer reports whether ctx came from AsServer.
func IsServer(ctx context.Context) bool {
	v, _ := ctx.Value(serverKey{}).(bool)
	return v
}
