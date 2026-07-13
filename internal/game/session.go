package game

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"time"
)

const SessionCookieName = "hearthlight_session"

func EnsureSession(response http.ResponseWriter, request *http.Request, forceSecure ...bool) error {
	if _, err := SessionToken(request); err == nil {
		response.Header().Set("Cache-Control", "no-store")
		WriteJSON(response, http.StatusOK, map[string]any{"ok": true})
		return nil
	}
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(bytes)
	http.SetCookie(response, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int((365 * 24 * time.Hour).Seconds()),
		HttpOnly: true,
		Secure:   request.TLS != nil || (len(forceSecure) > 0 && forceSecure[0]),
		SameSite: http.SameSiteStrictMode,
	})
	response.Header().Set("Cache-Control", "no-store")
	WriteJSON(response, http.StatusCreated, map[string]any{"ok": true})
	return nil
}

func SessionToken(request *http.Request) (string, error) {
	cookie, err := request.Cookie(SessionCookieName)
	if err != nil || !validSessionToken(cookie.Value) {
		return "", errors.New("valid Hearthlight session cookie required")
	}
	return cookie.Value, nil
}

func validSessionToken(token string) bool {
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	return err == nil && len(decoded) == 32
}
