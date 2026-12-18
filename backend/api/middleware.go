package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"restaurant-stock/auth"
)

type ctxKey string

const ctxUserKey ctxKey = "user"

type User struct {
	Username string
	Role     string
}

func UserFromCtx(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(ctxUserKey).(User)
	return u, ok
}

func requireAuth(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			if !strings.HasPrefix(h, "Bearer ") {
				writeErr(w, 401, "unauthorized"); return
			}
			c, err := auth.ParseToken(strings.TrimPrefix(h, "Bearer "))
			if err != nil { writeErr(w, 401, "invalid token"); return }
			allowed := len(roles) == 0
			for _, rr := range roles {
				if rr == c.Role { allowed = true; break }
			}
			if !allowed { writeErr(w, 403, "forbidden"); return }
			ctx := context.WithValue(r.Context(), ctxUserKey, User{Username: c.Username, Role: c.Role})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}