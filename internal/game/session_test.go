package game

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEnsureSessionIssuesOpaqueHTTPOnlyCookie(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	response := httptest.NewRecorder()
	if err := EnsureSession(response, request); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d", response.Code)
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != SessionCookieName || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("unexpected guest cookie: %#v", cookies)
	}
	if !validSessionToken(cookies[0].Value) {
		t.Fatal("issued session token is not valid")
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(response.Body.String(), cookies[0].Value) {
		t.Fatal("bearer token leaked into response body")
	}

	reuse := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	reuse.AddCookie(cookies[0])
	reusedResponse := httptest.NewRecorder()
	if err := EnsureSession(reusedResponse, reuse); err != nil {
		t.Fatal(err)
	}
	if reusedResponse.Code != http.StatusOK || len(reusedResponse.Result().Cookies()) != 0 {
		t.Fatalf("existing session was unexpectedly replaced: status=%d cookies=%v", reusedResponse.Code, reusedResponse.Result().Cookies())
	}
}

func TestSessionTokenRejectsQueryBearer(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/ws?token=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", nil)
	if _, err := SessionToken(request); err == nil {
		t.Fatal("query bearer token was accepted")
	}
}

func TestEnsureSessionCanForceSecureCookieBehindProxy(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "http://hearthlight.example/api/session", nil)
	response := httptest.NewRecorder()
	if err := EnsureSession(response, request, true); err != nil {
		t.Fatal(err)
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure {
		t.Fatalf("proxy deployment did not receive Secure cookie: %#v", cookies)
	}
}
