package social

import (
	"net/http"
	"strconv"
)

type groupsResponse struct {
	Groups []Membership `json:"groups"`
}

type roleResponse struct {
	Role Role `json:"role"`
}

type deletedResponse struct {
	Deleted bool `json:"deleted"`
}

func (s *Service) mountGroups(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/groups", s.handleListGroups)
	mux.HandleFunc("POST /v1/groups", s.handleCreateGroup)
	mux.HandleFunc("GET /v1/groups/mine", s.handleMyGroups)
	mux.HandleFunc("GET /v1/groups/{id}", s.handleGetGroup)
	mux.HandleFunc("PATCH /v1/groups/{id}", s.handleUpdateGroup)
	mux.HandleFunc("DELETE /v1/groups/{id}", s.handleDeleteGroup)
	mux.HandleFunc("POST /v1/groups/{id}/join", s.handleJoinGroup)
	mux.HandleFunc("POST /v1/groups/{id}/leave", s.handleLeaveGroup)
	mux.HandleFunc("GET /v1/groups/{id}/members", s.handleGroupMembers)
	mux.HandleFunc("POST /v1/groups/{id}/members/{account}/{op}", s.handleMemberOp)
}

// queryInt reads a non-negative decimal query parameter, 0 when absent.
func queryInt(w http.ResponseWriter, r *http.Request, name string) (int, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return 0, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 || strconv.Itoa(n) != raw {
		writeJSON(w, http.StatusBadRequest, errorResponse{"bad_request"})
		return 0, false
	}
	return n, true
}

func (s *Service) handleListGroups(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.bearer(w, r); !ok {
		return
	}
	q := r.URL.Query()
	f := GroupFilter{NamePrefix: q.Get("prefix"), Lang: q.Get("lang")}
	switch q.Get("open") {
	case "":
	case "true":
		f.Open = new(bool)
		*f.Open = true
	case "false":
		f.Open = new(bool)
	default:
		writeJSON(w, http.StatusBadRequest, errorResponse{"bad_request"})
		return
	}
	var ok bool
	if f.MinMembers, ok = queryInt(w, r, "minMembers"); !ok {
		return
	}
	if f.MaxMembers, ok = queryInt(w, r, "maxMembers"); !ok {
		return
	}
	limit, ok := queryInt(w, r, "limit")
	if !ok {
		return
	}
	if q.Has("limit") && limit == 0 {
		writeJSON(w, http.StatusBadRequest, errorResponse{"bad_request"})
		return
	}
	page, err := s.ListGroups(r.Context(), f, q.Get("cursor"), limit)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Service) handleCreateGroup(w http.ResponseWriter, r *http.Request) {
	account, ok := s.bearer(w, r)
	if !ok {
		return
	}
	var spec GroupSpec
	if !readBody(w, r, &spec) {
		return
	}
	g, err := s.CreateGroup(r.Context(), account, spec)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, g)
}

func (s *Service) handleMyGroups(w http.ResponseWriter, r *http.Request) {
	account, ok := s.bearer(w, r)
	if !ok {
		return
	}
	ms, err := s.GroupsOf(r.Context(), account)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, groupsResponse{Groups: ms})
}

func (s *Service) handleGetGroup(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.bearer(w, r); !ok {
		return
	}
	g, err := s.Group(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (s *Service) handleUpdateGroup(w http.ResponseWriter, r *http.Request) {
	account, ok := s.bearer(w, r)
	if !ok {
		return
	}
	var u GroupUpdate
	if !readBody(w, r, &u) {
		return
	}
	g, err := s.UpdateGroup(r.Context(), account, r.PathValue("id"), u)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (s *Service) handleDeleteGroup(w http.ResponseWriter, r *http.Request) {
	account, ok := s.bearer(w, r)
	if !ok {
		return
	}
	if err := s.DeleteGroup(r.Context(), account, r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, deletedResponse{Deleted: true})
}

func (s *Service) handleJoinGroup(w http.ResponseWriter, r *http.Request) {
	account, ok := s.bearer(w, r)
	if !ok {
		return
	}
	role, err := s.Join(r.Context(), r.PathValue("id"), account)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, roleResponse{Role: role})
}

func (s *Service) handleLeaveGroup(w http.ResponseWriter, r *http.Request) {
	account, ok := s.bearer(w, r)
	if !ok {
		return
	}
	if err := s.Leave(r.Context(), r.PathValue("id"), account); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, roleResponse{})
}

// handleGroupMembers lists a group's members to anyone signed in, and its requests and bans only to its owners and admins.
func (s *Service) handleGroupMembers(w http.ResponseWriter, r *http.Request) {
	account, ok := s.bearer(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	q := r.URL.Query()
	role := Role(q.Get("role"))
	limit, ok := queryInt(w, r, "limit")
	if !ok {
		return
	}
	if q.Has("limit") && limit == 0 {
		writeJSON(w, http.StatusBadRequest, errorResponse{"bad_request"})
		return
	}
	if role == Requested || role == Banned {
		m, _, err := s.Member(r.Context(), id, account)
		if err != nil {
			writeError(w, err)
			return
		}
		if m.Role != Owner && m.Role != Admin {
			if _, err := s.Group(r.Context(), id); err != nil {
				writeError(w, err)
				return
			}
			writeError(w, ErrGroupPermission)
			return
		}
	}
	page, err := s.Members(r.Context(), id, role, q.Get("cursor"), limit)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Service) handleMemberOp(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.bearer(w, r)
	if !ok {
		return
	}
	id, target := r.PathValue("id"), r.PathValue("account")
	var role Role
	var err error
	switch MemberOp(r.PathValue("op")) {
	case OpAccept:
		role, err = s.Accept(r.Context(), id, actor, target)
	case OpKick:
		role, err = s.Kick(r.Context(), id, actor, target)
	case OpBan:
		role, err = s.Ban(r.Context(), id, actor, target)
	case OpUnban:
		role, err = s.Unban(r.Context(), id, actor, target)
	case OpPromote:
		role, err = s.Promote(r.Context(), id, actor, target)
	case OpDemote:
		role, err = s.Demote(r.Context(), id, actor, target)
	default:
		writeJSON(w, http.StatusNotFound, errorResponse{"not_found"})
		return
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, roleResponse{Role: role})
}
