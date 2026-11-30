package cloudsave

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/nsgo-dev/game/pkg/online/admin"
)

// Permissions of the operator routes AdminRoutes returns. The built-in admin roles grant them: viewer has PermRead, support also PermReadPayload and PermRestore, operator and owner all four.
const (
	// PermRead lets an operator list an account's slots and their versions and read the store's statistics, without the payloads.
	PermRead = "cloudsave.read"
	// PermReadPayload lets an operator download a version's payload. It is separate from PermRead, and "*.read" does not grant it, because a save may hold personal data.
	PermReadPayload = "cloudsave.read.payload"
	// PermRestore lets an operator restore a kept version of a slot.
	PermRestore = "cloudsave.restore"
	// PermPurge lets an operator purge a slot or every slot of an account for good.
	PermPurge = "cloudsave.purge"
)

// Audit actions of the operator routes besides their permissions.
const (
	// ActionPurgeAccount is the audit action of purging every slot of an account; the route requires PermPurge.
	ActionPurgeAccount = "cloudsave.purge.account"
)

// adminBase is the path every cloud save operator route starts with.
const adminBase = admin.RoutePrefix + "cloudsave"

// maxRestoreBody bounds a restore request's JSON body.
const maxRestoreBody = 4 << 10

// AdminRoutes returns the service's operator routes for the admin listener (admin.ListenOptions.Routes, or admin.Server.Handle), each behind one permission. The admin server authenticates the operator, checks the permission and writes the audit record of every request that changes something, and of every payload download; the subject of each record is "account:<id>". Slot names are path segments, escaped as url.PathEscape does.
//
//	GET    /admin/v1/cloudsave/stats                                   cloudsave.read          -> {"accounts", "slots", "bytes"}
//	GET    /admin/v1/cloudsave/accounts/{id}/slots                     cloudsave.read          -> {"slots": [version]}, deleted slots included
//	GET    /admin/v1/cloudsave/accounts/{id}/slots/{slot}/versions     cloudsave.read          -> {"versions": [version]}, newest first
//	GET    /admin/v1/cloudsave/accounts/{id}/slots/{slot}/versions/{n} cloudsave.read.payload  -> the payload of version n, with ETag and Save-Version; audited
//	POST   /admin/v1/cloudsave/accounts/{id}/slots/{slot}/restore      cloudsave.restore       {"version", "ifMatch"} -> the new version
//	DELETE /admin/v1/cloudsave/accounts/{id}/slots/{slot}              cloudsave.purge         -> 204, the slot and its history purged
//	DELETE /admin/v1/cloudsave/accounts/{id}                           cloudsave.purge         -> 204, every slot of the account purged
//
// A restore writes the kept version's bytes back unchanged as the slot's next version, as Service.Restore does, conditional on the slot still holding the payload with hash ifMatch, or when ifMatch is omitted the payload it held when the request was read; a slot that changed in between answers 412 changed. The player's next sync receives the restored payload under the usual conflict rules. Its audit record carries the slot's hash before ("before", empty for a deleted slot) and after ("after"), the version restored ("version") and the version written ("written"). A slot purge's record carries the slot's hash before ("before") and how many versions went ("versions"), an account purge's how many slots went ("slots"). A purge of a slot or account that holds nothing answers 404.
//
// Errors are {"error": code} as in Handler, with bad_request 400 also for an invalid account ID or restore body; the admin server answers 401 unauthorized, 403 forbidden (with "permission") and 403 csrf itself.
func (s *Service) AdminRoutes() []admin.Route {
	slot := adminBase + "/accounts/{id}/slots/{slot}"
	return []admin.Route{
		{Method: http.MethodGet, Path: adminBase + "/stats", Permission: PermRead, Handler: s.adminStats},
		{Method: http.MethodGet, Path: adminBase + "/accounts/{id}/slots", Permission: PermRead, Handler: s.adminSlots},
		{Method: http.MethodGet, Path: slot + "/versions", Permission: PermRead, Handler: s.adminVersions},
		{Method: http.MethodGet, Path: slot + "/versions/{n}", Permission: PermReadPayload, AuditReads: true, Handler: s.adminPayload},
		{Method: http.MethodPost, Path: slot + "/restore", Permission: PermRestore, Handler: s.adminRestore},
		{Method: http.MethodDelete, Path: slot, Permission: PermPurge, Handler: s.adminPurgeSlot},
		{Method: http.MethodDelete, Path: adminBase + "/accounts/{id}", Permission: PermPurge, Action: ActionPurgeAccount, Handler: s.adminPurgeAccount},
	}
}

type statsResponse struct {
	Accounts int64 `json:"accounts"`
	Slots    int64 `json:"slots"`
	Bytes    int64 `json:"bytes"`
}

type restoreRequest struct {
	Version int64  `json:"version"`
	IfMatch string `json:"ifMatch,omitempty"`
}

func (s *Service) adminStats(w http.ResponseWriter, r *http.Request, _ *admin.Call) {
	st, err := s.Stats(r.Context())
	if err != nil {
		s.writeAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, statsResponse{Accounts: st.Accounts, Slots: st.Slots, Bytes: st.Bytes})
}

// adminCall names the call's account in its audit record and returns it with the slot, empty for a route without one.
func adminCall(r *http.Request, c *admin.Call) (account, slot string) {
	account, slot = r.PathValue("id"), r.PathValue("slot")
	c.SetSubject("account:" + account)
	if slot != "" {
		c.Set("slot", slot)
	}
	return account, slot
}

func (s *Service) adminSlots(w http.ResponseWriter, r *http.Request, c *admin.Call) {
	account, _ := adminCall(r, c)
	heads, err := s.allSlots(r, account)
	if err != nil {
		s.writeAdminError(w, err)
		return
	}
	resp := slotsResponse{Slots: make([]versionResponse, 0, len(heads))}
	for _, h := range heads {
		resp.Slots = append(resp.Slots, versionJSON(h))
	}
	writeJSON(w, http.StatusOK, resp)
}

// allSlots lists the newest version of each of the account's slots, deleted ones included, so an operator can find a deleted slot to restore.
func (s *Service) allSlots(r *http.Request, account string) ([]Version, error) {
	if err := validateAccount(account); err != nil {
		return nil, err
	}
	heads, err := s.store.Slots(r.Context(), account)
	if err != nil {
		return nil, s.storeErr("list", err)
	}
	return heads, nil
}

func (s *Service) adminVersions(w http.ResponseWriter, r *http.Request, c *admin.Call) {
	account, slot := adminCall(r, c)
	vs, err := s.Versions(r.Context(), account, slot)
	if err != nil {
		s.writeAdminError(w, err)
		return
	}
	resp := versionsResponse{Versions: make([]versionResponse, 0, len(vs))}
	for _, v := range vs {
		resp.Versions = append(resp.Versions, versionJSON(v))
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Service) adminPayload(w http.ResponseWriter, r *http.Request, c *admin.Call) {
	account, slot := adminCall(r, c)
	n, err := strconv.ParseInt(r.PathValue("n"), 10, 64)
	if err != nil || n < 1 {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "bad_request"})
		return
	}
	c.Set("version", n)
	v, err := s.Version(r.Context(), account, slot, n)
	if err != nil {
		s.writeAdminError(w, err)
		return
	}
	if v.Deleted {
		w.Header().Set(HeaderVersion, strconv.FormatInt(v.Number, 10))
		writeJSON(w, http.StatusGone, errorResponse{Error: "deleted"})
		return
	}
	c.Set("hash", v.Hash)
	writePayload(w, v)
}

func (s *Service) adminRestore(w http.ResponseWriter, r *http.Request, c *admin.Call) {
	account, slot := adminCall(r, c)
	var req restoreRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRestoreBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.More() || req.Version < 1 || req.IfMatch != "" && !validHash(req.IfMatch) {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "bad_request"})
		return
	}
	c.Set("version", req.Version)
	before := req.IfMatch
	if before == "" {
		// The restore is conditional on the head read here, so the record's "before" is the payload the restore replaced.
		vs, err := s.Versions(r.Context(), account, slot)
		if err != nil {
			s.writeAdminError(w, err)
			return
		}
		before = vs[0].Hash
	}
	c.Set("before", before)
	v, err := s.Restore(r.Context(), account, slot, req.Version, MatchHash(before))
	if err != nil {
		s.writeAdminError(w, err)
		return
	}
	c.Set("after", v.Hash)
	c.Set("written", v.Number)
	writeJSON(w, http.StatusOK, versionJSON(v))
}

func (s *Service) adminPurgeSlot(w http.ResponseWriter, r *http.Request, c *admin.Call) {
	account, slot := adminCall(r, c)
	vs, err := s.Versions(r.Context(), account, slot)
	if err != nil {
		s.writeAdminError(w, err)
		return
	}
	c.Set("before", vs[0].Hash)
	c.Set("versions", len(vs))
	if err := s.Purge(r.Context(), account, slot); err != nil {
		s.writeAdminError(w, err)
		return
	}
	writeDone(w, nil, s.cfg.MaxSlotBytes)
}

func (s *Service) adminPurgeAccount(w http.ResponseWriter, r *http.Request, c *admin.Call) {
	account, _ := adminCall(r, c)
	heads, err := s.allSlots(r, account)
	if err == nil && len(heads) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		s.writeAdminError(w, err)
		return
	}
	c.Set("slots", len(heads))
	if err := s.PurgeAccount(r.Context(), account); err != nil {
		s.writeAdminError(w, err)
		return
	}
	writeDone(w, nil, s.cfg.MaxSlotBytes)
}

// writeAdminError is writeError for the operator routes, where the account comes from the path rather than a token, so an invalid one is a bad request.
func (s *Service) writeAdminError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrInvalidAccount) {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "bad_request"})
		return
	}
	writeError(w, err, s.cfg.MaxSlotBytes)
}
