package sktorrent

import (
	"context"
	"errors"
	"html"
	"log"
	"strings"
	"time"

	"coconut/internal/fetch"
)

// SKTorrent's own search box suggests names while somebody types. Measured: no login is needed, 13 questions in 17 s were
// not refused, and a guest could search right after them, so they do not count in the limit of searches.
const (
	SuggestMost    = 30 // so many names mean that there may be more
	SuggestLetters = 3  // shorter words are not looked for
)

const noNamesPause = 5 * time.Minute

// SuggestGap: the box on the site does not ask more often either. Tests make it shorter.
var SuggestGap = time.Second

var errNoNames = errors.New("SKTorrent gives no suggestions now")

// Suggest returns names of torrents that hold words beginning with all the typed ones, in any order.
// A question that is still waiting when nobody wants it any more is not asked.
func (s *Client) Suggest(ctx context.Context, words string, still func() bool) ([]string, error) {
	return s.names.Get(ctx, words, 12*time.Second, func(ctx context.Context) ([]string, time.Duration, error) {
		if time.Now().UnixMilli() < s.noNames.Load() {
			return nil, 0, errNoNames
		}
		for time.Until(s.suggest.Turn()) > 0 {
			select {
			case <-ctx.Done():
				return nil, 0, fetch.ErrBusy
			case <-time.After(30 * time.Millisecond):
			}
			if !still() {
				return nil, 0, errTypedOn
			}
		}
		var names []string
		err := s.suggest.Do(ctx, func() error {
			return s.Web.GetJSON(ctx, 6*time.Second, fetch.Query(URL+"search.php", "term", words), s.header(Account{}), &names)
		})
		if err != nil && !fetch.Waiting(err) { // it is out of order, or gone
			s.noNames.Store(time.Now().Add(noNamesPause).UnixMilli())
			log.Printf("SKTorrent gives no suggestions, typed names are searched for the next %v: %v", noNamesPause, err)
		}
		for i, n := range names {
			names[i] = strings.TrimSpace(html.UnescapeString(n))
		}
		return names, 10 * time.Minute, err
	})
}
