package mcpserver

import (
	"context"
	"net/http"
)

// otelhttp records the query string on server spans (url.query), and a query
// string can carry users' search text. It has no option to leave it out, so
// hideQuery takes the query off the request before the span starts, and
// restoreQuery, wrapped directly inside otelhttp, puts it back for the handlers.

type hiddenQueryKey struct{}

func hideQuery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), hiddenQueryKey{}, r.URL.RawQuery)
		hidden := r.Clone(ctx)
		hidden.URL.RawQuery = ""
		next.ServeHTTP(w, hidden)
	})
}

func restoreQuery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query, _ := r.Context().Value(hiddenQueryKey{}).(string)
		r.URL.RawQuery = query
		next.ServeHTTP(w, r)
	})
}
