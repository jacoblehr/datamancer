package server

import (
	"context"
	"net/http"
)

// WebSockets are long-lived; ordinary HTTP work has the same two-minute budget
// as scheduled workflows. Earlier caller deadlines/cancellation still win.
func withOperationBudget(next http.Handler) http.Handler {
	active := make(chan struct{}, 2)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/events" {
			next.ServeHTTP(w, r)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), operationTimeout)
		defer cancel()
		if ctx.Err() != nil {
			writeError(w, http.StatusRequestTimeout, "request cancelled")
			return
		}
		select {
		case active <- struct{}{}:
			defer func() { <-active }()
		case <-ctx.Done():
			writeError(w, http.StatusGatewayTimeout, "request execution budget exhausted while waiting")
			return
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
