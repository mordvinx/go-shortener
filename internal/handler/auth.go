package handler

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
)

const userCookie = "user_id"

type userKey struct{}

type requestUser struct {
	id            string
	invalidCookie bool
}

func userFrom(r *http.Request) requestUser {
	user, ok := r.Context().Value(userKey{}).(requestUser)
	if !ok {
		return requestUser{invalidCookie: true}
	}
	return user
}

func cookieSignature(key []byte, id string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(id))
	return mac.Sum(nil)
}

func verifyUserCookie(key []byte, token string) string {
	id, signature, ok := strings.Cut(token, ".")
	if !ok || id == "" {
		return ""
	}
	decoded, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil || !hmac.Equal(decoded, cookieSignature(key, id)) {
		return ""
	}
	return id
}

func userAuthentication(key []byte) func(http.Handler) http.Handler {
	if len(key) == 0 {
		key = make([]byte, 32)
		_, _ = rand.Read(key)
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var user requestUser
			if cookie, err := r.Cookie(userCookie); err == nil {
				user.id = verifyUserCookie(key, cookie.Value)
				user.invalidCookie = user.id == ""
			}
			if user.id == "" {
				user.id = rand.Text()
				token := user.id + "." + base64.RawURLEncoding.EncodeToString(cookieSignature(key, user.id))
				http.SetCookie(w, &http.Cookie{
					Name: userCookie, Value: token, Path: "/", HttpOnly: true,
					Secure: r.TLS != nil, SameSite: http.SameSiteLaxMode, MaxAge: 365 * 24 * 60 * 60,
				})
			}
			ctx := context.WithValue(r.Context(), userKey{}, user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
