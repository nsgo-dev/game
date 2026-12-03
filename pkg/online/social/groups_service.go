package social

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/language"
)

// Group event kinds delivered to Options.Notifier.
const (
	// EventGroupJoinRequested is sent to each owner and admin of a closed group when an account asks to join it.
	EventGroupJoinRequested EventKind = "group_join_requested"
	// EventGroupJoinAccepted is sent to an account whose request an owner or admin accepted.
	EventGroupJoinAccepted EventKind = "group_join_accepted"
	// EventGroupKicked is sent to an account removed from a group, or whose request was declined.
	EventGroupKicked EventKind = "group_kicked"
	// EventGroupBanned is sent to an account banned from a group.
	EventGroupBanned EventKind = "group_banned"
	// EventGroupRoleChanged is sent to an account promoted or demoted; Event.Role is its new role.
	EventGroupRoleChanged EventKind = "group_role_changed"
)

// GroupSpec describes a group to create.
type GroupSpec struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	AvatarURL   string `json:"avatarUrl,omitempty"`
	Lang        string `json:"lang,omitempty"`
	Open        bool   `json:"open,omitempty"`
	// MaxMembers is the member limit; 0 uses Config.DefaultMaxMembers, which is also the most a player may set.
	MaxMembers int `json:"maxMembers,omitempty"`
	// Metadata is JSON that only server code (AsServer) may set.
	Metadata json.RawMessage `json:"-"`
}

// groupActor returns the store's actor for a call by account: empty for server code.
func groupActor(ctx context.Context, account string) (string, error) {
	if IsServer(ctx) {
		return "", nil
	}
	if !validAccount(account) {
		return "", ErrInvalidAccount
	}
	return account, nil
}

// checkGroupFields validates the fields of g that set marks, canonicalizing the name's spacing and the language tag in place.
func (s *Service) checkGroupFields(ctx context.Context, g *Group, set GroupUpdate) error {
	if set.Name != nil {
		name, err := s.checkGroupName(g.Name)
		if err != nil {
			return err
		}
		g.Name = name
	}
	if set.Description != nil && !validGroupText(g.Description, MaxGroupDescriptionLength, true) {
		return fmt.Errorf("%w: description", ErrInvalidGroup)
	}
	if set.AvatarURL != nil && g.AvatarURL != "" {
		u, err := url.Parse(g.AvatarURL)
		if err != nil || len(g.AvatarURL) > MaxGroupAvatarURLLength || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || !validGroupText(g.AvatarURL, MaxGroupAvatarURLLength, false) {
			return fmt.Errorf("%w: avatar URL", ErrInvalidGroup)
		}
	}
	if set.Lang != nil && g.Lang != "" {
		tag, err := language.Parse(g.Lang)
		if err != nil || len(g.Lang) > MaxGroupLangLength {
			return fmt.Errorf("%w: language tag", ErrInvalidGroup)
		}
		g.Lang = tag.String()
	}
	if set.MaxMembers != nil && (g.MaxMembers < 1 || (!IsServer(ctx) && g.MaxMembers > s.cfg.EffectiveDefaultMaxMembers())) {
		return fmt.Errorf("%w: member limit", ErrInvalidGroup)
	}
	if set.Metadata != nil && len(g.Metadata) > 0 && (len(g.Metadata) > MaxGroupMetadataBytes || !json.Valid(g.Metadata)) {
		return fmt.Errorf("%w: metadata", ErrInvalidGroup)
	}
	return nil
}

// everyGroupField marks every field for checkGroupFields.
var everyGroupField = GroupUpdate{Name: new(string), Description: new(string), AvatarURL: new(string), Lang: new(string), Open: new(bool), MaxMembers: new(int), Metadata: new(json.RawMessage)}

// checkGroupName trims name and checks its length, characters and Options.GroupNameFilter.
func (s *Service) checkGroupName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	shortest, longest := s.cfg.GroupNameLengths()
	if n := utf8.RuneCountInString(name); !utf8.ValidString(name) || n < shortest || n > longest || !validGroupText(name, longest, false) || GroupNameKey(name) == "" {
		return "", fmt.Errorf("%w: name must be %d to %d characters with no control characters", ErrInvalidGroup, shortest, longest)
	}
	if s.nameFilter != nil {
		if err := s.nameFilter(name); err != nil {
			return "", fmt.Errorf("%w: %w", ErrInvalidGroup, err)
		}
	}
	return name, nil
}

func newGroupID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// CreateGroup creates a group from spec with owner as its owner. Only server code (AsServer) may set Metadata or a MaxMembers above Config.DefaultMaxMembers. It returns ErrInvalidGroup for a field outside its rules, ErrGroupNameTaken, and ErrLimit when owner already belongs to or has requested Config.MaxGroupsPerAccount groups.
func (s *Service) CreateGroup(ctx context.Context, owner string, spec GroupSpec) (Group, error) {
	if !validAccount(owner) {
		return Group{}, ErrInvalidAccount
	}
	if len(spec.Metadata) > 0 && !IsServer(ctx) {
		return Group{}, ErrGroupPermission
	}
	g := Group{
		ID:          newGroupID(),
		Name:        spec.Name,
		Description: spec.Description,
		AvatarURL:   spec.AvatarURL,
		Lang:        spec.Lang,
		Open:        spec.Open,
		MaxMembers:  spec.MaxMembers,
		Metadata:    spec.Metadata,
		Created:     normalizeTime(s.now()),
	}
	if g.MaxMembers == 0 {
		g.MaxMembers = s.cfg.EffectiveDefaultMaxMembers()
	}
	if err := s.checkGroupFields(ctx, &g, everyGroupField); err != nil {
		return Group{}, err
	}
	created, err := s.groups.CreateGroup(ctx, g, owner, s.cfg.EffectiveMaxGroupsPerAccount())
	if err != nil {
		return Group{}, err
	}
	s.syncGroupChat(ctx, created.ID, owner, Owner)
	return created, nil
}

// UpdateGroup changes the fields u sets on group id, for its owners and admins or server code. Only server code may set Metadata or a MaxMembers above Config.DefaultMaxMembers.
func (s *Service) UpdateGroup(ctx context.Context, actor, id string, u GroupUpdate) (Group, error) {
	actor, err := groupActor(ctx, actor)
	if err != nil {
		return Group{}, err
	}
	if !ValidGroupID(id) {
		return Group{}, ErrGroupNotFound
	}
	if u.Metadata != nil && !IsServer(ctx) {
		return Group{}, ErrGroupPermission
	}
	next := ApplyGroupUpdate(Group{}, u)
	if err := s.checkGroupFields(ctx, &next, u); err != nil {
		return Group{}, err
	}
	if u.Name != nil {
		u.Name = &next.Name
	}
	if u.Lang != nil {
		u.Lang = &next.Lang
	}
	return s.groups.UpdateGroup(ctx, id, actor, u)
}

// DeleteGroup removes group id with all its members, requests and bans, for its owners or server code.
func (s *Service) DeleteGroup(ctx context.Context, actor, id string) error {
	actor, err := groupActor(ctx, actor)
	if err != nil {
		return err
	}
	if !ValidGroupID(id) {
		return ErrGroupNotFound
	}
	if err := s.groups.DeleteGroup(ctx, id, actor); err != nil {
		return err
	}
	if s.chat != nil {
		s.chatMu.Lock()
		defer s.chatMu.Unlock()
		ch := groupChannel(id)
		for _, m := range s.chat.Members(ch) {
			s.chat.Leave(ch, m)
		}
	}
	return nil
}

// Group returns group id.
func (s *Service) Group(ctx context.Context, id string) (Group, error) {
	if !ValidGroupID(id) {
		return Group{}, ErrGroupNotFound
	}
	return s.groups.Group(ctx, id)
}

// Join adds account to group id: as a member of an open group, as a request in a closed one, or as a member of any group under AsServer. An account already in the group keeps its role. It returns the account's role, ErrGroupBanned, ErrGroupFull, or ErrLimit when the account already belongs to or has requested Config.MaxGroupsPerAccount groups.
func (s *Service) Join(ctx context.Context, id, account string) (Role, error) {
	return s.changeMember(ctx, id, OpJoin, account, account)
}

// Leave removes account from group id or withdraws its request. A banned account stays banned (ErrGroupBanned) and the last owner cannot leave (ErrLastOwner).
func (s *Service) Leave(ctx context.Context, id, account string) error {
	_, err := s.changeMember(ctx, id, OpLeave, account, account)
	return err
}

// Accept turns target's request to join group id into membership, for owners and admins. It returns ErrNotMember when target has not requested and ErrGroupFull at MaxMembers.
func (s *Service) Accept(ctx context.Context, id, actor, target string) (Role, error) {
	return s.changeMember(ctx, id, OpAccept, actor, target)
}

// Kick removes target from group id, or declines its request, and returns its role afterwards: empty, or Banned for a banned account, which a kick leaves banned. Owners kick admins, members and requests; admins kick members and requests; only server code kicks an owner, and never the last one.
func (s *Service) Kick(ctx context.Context, id, actor, target string) (Role, error) {
	return s.changeMember(ctx, id, OpKick, actor, target)
}

// Ban bans target from group id under Kick's rules, also when it is outside the group; a banned account cannot join or request until Unban.
func (s *Service) Ban(ctx context.Context, id, actor, target string) (Role, error) {
	return s.changeMember(ctx, id, OpBan, actor, target)
}

// Unban lifts target's ban from group id, for owners and admins.
func (s *Service) Unban(ctx context.Context, id, actor, target string) (Role, error) {
	return s.changeMember(ctx, id, OpUnban, actor, target)
}

// Promote raises target one role in group id: a member to admin, for owners and admins, or an admin to owner, for owners.
func (s *Service) Promote(ctx context.Context, id, actor, target string) (Role, error) {
	return s.changeMember(ctx, id, OpPromote, actor, target)
}

// Demote lowers target one role in group id: an owner to admin, for owners and never the last one, or an admin to member, for owners or the admin itself.
func (s *Service) Demote(ctx context.Context, id, actor, target string) (Role, error) {
	return s.changeMember(ctx, id, OpDemote, actor, target)
}

func (s *Service) changeMember(ctx context.Context, id string, op MemberOp, actor, target string) (Role, error) {
	actor, err := groupActor(ctx, actor)
	if err != nil {
		return "", err
	}
	if !validAccount(target) {
		return "", ErrInvalidAccount
	}
	if !ValidGroupID(id) {
		return "", ErrGroupNotFound
	}
	now := normalizeTime(s.now())
	before, role, err := s.groups.ChangeMember(ctx, MemberChange{Group: id, Op: op, Actor: actor, Target: target}, s.cfg.EffectiveMaxGroupsPerAccount(), now)
	if err != nil {
		return "", err
	}
	s.syncGroupChat(ctx, id, target, role)
	if role != before {
		s.notifyGroup(ctx, id, op, actor, target, role, now)
	}
	return role, nil
}

// syncGroupChat sets account's place in group id's chat channel from its role in the store, read after the call that changed it committed. Syncs run one at a time, so the last one reads the last committed role, and concurrent calls, such as a join and a kick of the same account, cannot leave a removed account in the channel by applying their changes in the opposite order. A failed read falls back to role, the role the call itself left.
func (s *Service) syncGroupChat(ctx context.Context, id, account string, role Role) {
	if s.chat == nil {
		return
	}
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	if m, ok, err := s.groups.Member(context.WithoutCancel(ctx), id, account); err == nil {
		role = ""
		if ok {
			role = m.Role
		}
	}
	if role.Belongs() {
		s.chat.Join(groupChannel(id), account)
	} else {
		s.chat.Leave(groupChannel(id), account)
	}
}

func (s *Service) notifyGroup(ctx context.Context, id string, op MemberOp, actor, target string, role Role, now time.Time) {
	if s.notifier == nil {
		return
	}
	ev := Event{To: target, From: actor, Group: id, Role: role, At: now}
	switch {
	case op == OpJoin && role == Requested:
		ev.Kind, ev.From = EventGroupJoinRequested, target
		for _, r := range []Role{Owner, Admin} {
			page, err := s.groups.Members(ctx, id, r, "", MaxGroupPageLimit)
			if err != nil {
				return
			}
			for _, m := range page.Members {
				ev.To = m.Account
				s.notifier.NotifySocialEvent(ctx, ev)
			}
		}
		return
	case op == OpAccept:
		ev.Kind = EventGroupJoinAccepted
	case op == OpKick:
		ev.Kind = EventGroupKicked
	case op == OpBan:
		ev.Kind = EventGroupBanned
	case op == OpPromote || op == OpDemote:
		ev.Kind = EventGroupRoleChanged
	default:
		return
	}
	s.notifier.NotifySocialEvent(ctx, ev)
}

// Member returns account's role in group id and whether it has one.
func (s *Service) Member(ctx context.Context, id, account string) (GroupMember, bool, error) {
	if !validAccount(account) {
		return GroupMember{}, false, ErrInvalidAccount
	}
	if !ValidGroupID(id) {
		return GroupMember{}, false, ErrGroupNotFound
	}
	return s.groups.Member(ctx, id, account)
}

// Members returns a page of group id's accounts holding role, or its owners, admins and members when role is empty, ordered by account. A zero limit uses DefaultGroupPageLimit.
func (s *Service) Members(ctx context.Context, id string, role Role, cursor string, limit int) (MemberPage, error) {
	if !ValidGroupID(id) {
		return MemberPage{}, ErrGroupNotFound
	}
	if limit == 0 {
		limit = DefaultGroupPageLimit
	}
	if (role != "" && !role.Valid()) || limit < 1 || limit > MaxGroupPageLimit || !utf8.ValidString(cursor) {
		return MemberPage{}, ErrInvalidQuery
	}
	return s.groups.Members(ctx, id, role, cursor, limit)
}

// GroupsOf returns the groups account belongs to or has requested, with its role in each, ordered by group ID.
func (s *Service) GroupsOf(ctx context.Context, account string) ([]Membership, error) {
	if !validAccount(account) {
		return nil, ErrInvalidAccount
	}
	return s.groups.GroupsOf(ctx, account)
}

// ListGroups returns a page of groups matching f, ordered by case-folded name. A zero limit uses DefaultGroupPageLimit; the cursor is the previous page's Next.
func (s *Service) ListGroups(ctx context.Context, f GroupFilter, cursor string, limit int) (GroupPage, error) {
	if limit == 0 {
		limit = DefaultGroupPageLimit
	}
	if limit < 1 || limit > MaxGroupPageLimit || !utf8.ValidString(cursor) || !utf8.ValidString(f.NamePrefix) || len(f.NamePrefix) > 4*MaxGroupNameLength || f.MinMembers < 0 || f.MaxMembers < 0 {
		return GroupPage{}, ErrInvalidQuery
	}
	if f.Lang != "" {
		tag, err := language.Parse(f.Lang)
		if err != nil || len(f.Lang) > MaxGroupLangLength {
			return GroupPage{}, ErrInvalidQuery
		}
		f.Lang = tag.String()
	}
	return s.groups.ListGroups(ctx, f, cursor, limit)
}

func groupChannel(id string) string { return ChannelID(GroupChannel, id, "") }
