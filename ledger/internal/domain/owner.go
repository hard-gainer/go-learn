package domain

import "context"

const LegacyOwner = "00000000-0000-0000-0000-000000000000"

type ownerKey struct{}

func WithOwner(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ownerKey{}, id)
}

func Owner(ctx context.Context) string {
	if id, ok := ctx.Value(ownerKey{}).(string); ok {
		return id
	}
	return LegacyOwner
}
