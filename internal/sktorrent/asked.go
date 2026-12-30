package sktorrent

import (
	"context"
	"errors"
)

// Every request that counts in the limit of searches is told to the debug page, with what it was for.
// Suggestions and the pages of torrents of a logged in account do not count.

type reason struct{}

// For says what the requests made with this context are for: play, typing, page, picture or list.
func For(ctx context.Context, why string) context.Context {
	return context.WithValue(ctx, reason{}, why)
}

// ask tells about one request. found is -1 when the answer is not a list of torrents.
func (s *Client) ask(ctx context.Context, why, what string, found int, err error) {
	if s.Asked == nil || errors.Is(err, context.Canceled) {
		return
	}
	if why == "" {
		why, _ = ctx.Value(reason{}).(string)
	}
	s.Asked(why, what, found, err)
}
