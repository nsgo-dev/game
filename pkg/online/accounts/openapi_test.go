package accounts

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/online/accounts/authtoken"
	"github.com/nsgo-dev/game/pkg/online/admin"
	"github.com/nsgo-dev/game/pkg/online/audit"
	"github.com/pb33f/libopenapi"
	validator "github.com/pb33f/libopenapi-validator"
	"github.com/pb33f/libopenapi-validator/config"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
)

func loadOpenAPI(t *testing.T) (*v3.Document, validator.Validator) {
	t.Helper()
	doc, err := libopenapi.NewDocument(openapiSpec)
	if err != nil {
		t.Fatalf("libopenapi.NewDocument: %v", err)
	}
	if !strings.HasPrefix(doc.GetVersion(), "3.1.") {
		t.Fatalf("openapi version = %q, want 3.1.x", doc.GetVersion())
	}
	model, err := doc.BuildV3Model()
	if err != nil {
		t.Fatalf("BuildV3Model: %v", err)
	}
	v, errs := validator.NewValidator(doc, config.WithStrictMode(), config.WithFormatAssertions())
	if len(errs) > 0 {
		t.Fatalf("NewValidator: %v", errs)
	}
	t.Cleanup(v.Release)
	return &model.Model, v
}

func TestOpenAPIDocumentValid(t *testing.T) {
	model, v := loadOpenAPI(t)
	if model.Info == nil || model.Info.Version == "" {
		t.Fatal("openapi.yaml must declare info.version")
	}
	if ok, errs := v.ValidateDocument(); !ok {
		for _, err := range errs {
			t.Errorf("document validation error: %s", err.Error())
		}
	}
}

func TestOpenAPIDocumentsEveryAccountRoute(t *testing.T) {
	model, _ := loadOpenAPI(t)
	key, err := authtoken.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(DefaultConfig("https://accounts.example.com", "test-game"), Options{Store: NewMemoryStore(), Key: key})
	if err != nil {
		t.Fatal(err)
	}
	_, got := svc.newMux()
	for _, route := range svc.AdminRoutes() {
		got = append(got, route.Method+" "+route.Path)
	}
	var want []string
	for path, item := range model.Paths.PathItems.FromOldest() {
		for method := range item.GetOperations().FromOldest() {
			want = append(want, strings.ToUpper(method)+" "+path)
		}
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("handler routes = %v, documented routes = %v", got, want)
	}
}

func TestOpenAPIDocumentsEveryErrorCode(t *testing.T) {
	model, _ := loadOpenAPI(t)
	documented := map[string]bool{}
	item, ok := model.Components.Schemas.Get("Error")
	if ok {
		errSchema := item.Schema()
		if errSchema == nil || errSchema.Properties == nil {
			t.Fatal("Error schema has no properties")
		}
		prop, ok := errSchema.Properties.Get("error")
		if !ok || prop.Schema() == nil {
			t.Fatal("Error schema has no error property")
		}
		for _, value := range prop.Schema().Enum {
			documented[value.Value] = true
		}
	}
	fset := token.NewFileSet()
	literals := map[string]bool{}
	for _, name := range []string{"http.go", "admin_http.go"} {
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			id, ok := lit.Type.(*ast.Ident)
			if !ok || id.Name != "errorResponse" {
				return true
			}
			for _, elt := range lit.Elts {
				value, ok := elt.(*ast.BasicLit)
				if !ok || value.Kind != token.STRING {
					continue
				}
				if text, err := strconv.Unquote(value.Value); err == nil {
					literals[text] = true
				}
			}
			return true
		})
	}
	for _, code := range []string{"unauthorized", "forbidden", "csrf"} {
		literals[code] = true
	}
	for code := range literals {
		if !documented[code] {
			t.Errorf("handler writes error %q but OpenAPI does not document it", code)
		}
	}
}

func TestOpenAPIEndpointServesEmbeddedDocument(t *testing.T) {
	h := (&Service{}).Handler()
	r := httptest.NewRequest(http.MethodGet, "/v1/openapi.yaml", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/yaml" {
		t.Fatalf("GET /v1/openapi.yaml = %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	if !bytes.Equal(w.Body.Bytes(), openapiSpec) {
		t.Fatal("GET /v1/openapi.yaml body does not match openapi.yaml")
	}
}

func TestOpenAPIPlayerContract(t *testing.T) {
	_, validator := loadOpenAPI(t)
	key, err := authtoken.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(DefaultConfig("https://accounts.example.com", "test-game"), Options{Store: NewMemoryStore(), Key: key})
	if err != nil {
		t.Fatal(err)
	}
	h := svc.Handler()
	call := func(method, path, body, token string) (int, []byte) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		resp := rec.Result()
		if ok, errs := validator.ValidateHttpResponse(req, resp); !ok {
			for _, err := range errs {
				t.Errorf("%s %s response failed OpenAPI validation: %s", method, path, err.Error())
			}
		}
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return rec.Code, data
	}
	if code, _ := call(http.MethodGet, "/v1/openapi.yaml", "", ""); code != http.StatusOK {
		t.Fatalf("GET /v1/openapi.yaml = %d", code)
	}
	if code, _ := call(http.MethodGet, "/v1/keys", "", ""); code != http.StatusOK {
		t.Fatalf("GET /v1/keys = %d", code)
	}
	for _, route := range []string{"/v1/me", "/v1/me/export"} {
		if code, body := call(http.MethodGet, route, "", ""); code != http.StatusUnauthorized || !bytes.Contains(body, []byte(`"error":"invalid_token"`)) {
			t.Fatalf("GET %s without token = %d %s", route, code, body)
		}
	}
	code, body := call(http.MethodPost, "/v1/guest", "{}", "")
	if code != http.StatusCreated {
		t.Fatalf("POST /v1/guest = %d %s", code, body)
	}
	var credentials struct {
		Session string `json:"session"`
	}
	if err := json.Unmarshal(body, &credentials); err != nil || credentials.Session == "" {
		t.Fatalf("guest response = %s", body)
	}
	code, body = call(http.MethodPost, "/v1/refresh", `{"session":"`+credentials.Session+`","audience":"accounts"}`, "")
	if code != http.StatusOK {
		t.Fatalf("POST /v1/refresh = %d %s", code, body)
	}
	var refreshed struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &refreshed); err != nil || refreshed.Token == "" {
		t.Fatalf("refresh response = %s", body)
	}
	code, body = call(http.MethodGet, "/v1/me", "", refreshed.Token)
	if code != http.StatusOK {
		t.Fatalf("GET /v1/me = %d %s", code, body)
	}
	var profile struct {
		Account string `json:"account"`
		Guest   bool   `json:"guest"`
	}
	if err := json.Unmarshal(body, &profile); err != nil || profile.Account == "" || !profile.Guest {
		t.Fatalf("profile response = %s", body)
	}
	code, body = call(http.MethodPost, "/v1/register", `{"email":"registered@example.com","password":"registered password 1"}`, "")
	if code != http.StatusCreated {
		t.Fatalf("POST /v1/register = %d %s", code, body)
	}
	var registered struct {
		Session string `json:"session"`
	}
	if err := json.Unmarshal(body, &registered); err != nil || registered.Session == "" {
		t.Fatalf("register response = %s", body)
	}
	if code, body := call(http.MethodPost, "/v1/signin/email", `{"email":"registered@example.com","password":"registered password 1"}`, ""); code != http.StatusOK {
		t.Fatalf("POST /v1/signin/email = %d %s", code, body)
	}
	if code, _ := call(http.MethodPost, "/v1/signin/identity", `{"provider":"unknown","credential":"x"}`, ""); code != http.StatusBadRequest {
		t.Fatalf("POST /v1/signin/identity = %d", code)
	}
	if code, _ := call(http.MethodPost, "/v1/link/email", `{"email":"guest-linked@example.com","password":"guest password 1"}`, refreshed.Token); code != http.StatusNoContent {
		t.Fatalf("POST /v1/link/email = %d", code)
	}
	if code, _ := call(http.MethodPost, "/v1/link/identity", `{"provider":"unknown","credential":"x"}`, refreshed.Token); code != http.StatusBadRequest {
		t.Fatalf("POST /v1/link/identity = %d", code)
	}
	if code, _ := call(http.MethodPost, "/v1/unlink/identity", `{"provider":"unknown"}`, refreshed.Token); code != http.StatusNotFound {
		t.Fatalf("POST /v1/unlink/identity = %d", code)
	}
	if code, body := call(http.MethodPost, "/v1/refresh", `{"session":"`+registered.Session+`","audience":"accounts"}`, ""); code != http.StatusOK {
		t.Fatalf("POST /v1/refresh (registered) = %d %s", code, body)
	} else {
		var registeredRefresh struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(body, &registeredRefresh); err != nil || registeredRefresh.Token == "" {
			t.Fatalf("registered refresh response = %s", body)
		}
		if code, _ := call(http.MethodPost, "/v1/password", `{"oldPassword":"registered password 1","newPassword":"registered password 2","session":"`+registered.Session+`"}`, registeredRefresh.Token); code != http.StatusNoContent {
			t.Fatalf("POST /v1/password = %d", code)
		}
	}
	if code, _ := call(http.MethodPost, "/v1/signout", `{"session":"`+registered.Session+`"}`, ""); code != http.StatusNoContent {
		t.Fatalf("POST /v1/signout = %d", code)
	}
	if code, _ := call(http.MethodDelete, "/v1/me", "", refreshed.Token); code != http.StatusNoContent {
		t.Fatalf("DELETE /v1/me = %d", code)
	}
}

type openAPIAudit struct{}

func (openAPIAudit) Log(audit.Record) {}

func TestOpenAPIOperatorContract(t *testing.T) {
	model, validator := loadOpenAPI(t)
	key, err := authtoken.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(DefaultConfig("https://accounts.example.com", "test-game"), Options{Store: NewMemoryStore(), Key: key})
	if err != nil {
		t.Fatal(err)
	}
	account, err := svc.Register(t.Context(), "operator-contract@example.com", "operator password 1")
	if err != nil {
		t.Fatal(err)
	}
	passwordHash, err := admin.HashPassword("operator password 1", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	operators, err := admin.ParseOperators([]byte("version: 1\noperators:\n  - id: ada\n    role: owner\n    password: " + passwordHash + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	adminKey, err := authtoken.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := authtoken.NewSigner(adminKey, "https://accounts.example.com", "test-game", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	adminVerifier, err := authtoken.NewVerifierFor(signer.KeySet(), authtoken.AdminAudience)
	if err != nil {
		t.Fatal(err)
	}
	srv, err := admin.New(admin.Options{Service: "accounts", Operators: operators, Tokens: adminVerifier, Audit: openAPIAudit{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range svc.AdminRoutes() {
		if err := srv.Handle(route); err != nil {
			t.Fatal(err)
		}
	}
	token, _, err := signer.IssueFor("op:ada", authtoken.AdminAudience)
	if err != nil {
		t.Fatal(err)
	}
	check := func(method, path, body, wantStatus string) {
		t.Helper()
		req := httptest.NewRequest(method, "http://admin.internal"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != map[string]int{"ok": http.StatusOK, "no-content": http.StatusNoContent, "bad-request": http.StatusBadRequest, "not-found": http.StatusNotFound}[wantStatus] {
			t.Fatalf("%s %s = %d %s", method, path, rec.Code, rec.Body)
		}
		resp := rec.Result()
		defer resp.Body.Close()
		if ok, errs := validator.ValidateHttpResponse(req, resp); !ok {
			for _, e := range errs {
				t.Errorf("%s %s response failed OpenAPI validation: %s", method, path, e.Error())
			}
		}
	}
	check(http.MethodGet, "/admin/v1/accounts?q=operator%40example.com", "", "ok")
	check(http.MethodGet, "/admin/v1/accounts/"+account.AccountID, "", "ok")
	check(http.MethodPost, "/admin/v1/accounts/"+account.AccountID+"/suspend", `{"reason":"contract"}`, "ok")
	check(http.MethodPost, "/admin/v1/accounts/"+account.AccountID+"/sessions/revoke", "{}", "ok")
	check(http.MethodGet, "/admin/v1/accounts/"+account.AccountID+"/export", "", "ok")
	check(http.MethodDelete, "/admin/v1/accounts/"+account.AccountID+"/suspend", "", "no-content")
	check(http.MethodPost, "/admin/v1/accounts/"+account.AccountID+"/unlink", `{"provider":"unknown"}`, "not-found")
	check(http.MethodDelete, "/admin/v1/accounts/"+account.AccountID, "", "no-content")
	_ = model
}
