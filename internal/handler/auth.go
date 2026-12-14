package handler

import (
	"context"
	"crypto/rand"
	"net/http"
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

func userAuthentication(key []byte) func(http.Handler) http.Handler {
	if len(key) == 0 {
		key = make([]byte, 32)
		_, _ = rand.Read(key)
	}
	tokens := userTokens{key: key}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var user requestUser
			if cookie, err := r.Cookie(userCookie); err == nil {
				user.id = tokens.verify(cookie.Value)
				user.invalidCookie = user.id == ""
			}
			if user.id == "" {
				user.id = rand.Text()
				token, err := tokens.issue(user.id)
				if err != nil {
					http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
					return
				}
				http.SetCookie(w, &http.Cookie{
					Name: userCookie, Value: token, Path: "/", HttpOnly: true,
					Secure: r.TLS != nil, SameSite: http.SameSiteLaxMode, MaxAge: int(userTokenLifetime.Seconds()),
				})
			}
			ctx := context.WithValue(r.Context(), userKey{}, user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
