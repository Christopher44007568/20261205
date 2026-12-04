package server

import (
	"context"
	"net/http"
)

type ctxKey struct{}

func withIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

func mustIdentity(r *http.Request) Identity {
	if id, ok := r.Context().Value(ctxKey{}).(Identity); ok {
		return id
	}
	return identityFrom(r)
}
