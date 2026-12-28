package server

import (
	"context"
	"net/http"
)

const (
	heavyOperationSlots      = 2
	runControlOperationSlots = 2
)

// operationBudget gives a group of handlers a shared concurrency limit and a
// single time budget for both admission and execution. Earlier caller deadlines
// and cancellation still win.
func operationBudget(slots int) func(http.HandlerFunc) http.HandlerFunc {
	active := make(chan struct{}, slots)
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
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
			if ctx.Err() != nil {
				writeError(w, http.StatusGatewayTimeout, "request execution budget exhausted while waiting")
				return
			}
			next(w, r.WithContext(ctx))
		}
	}
}
