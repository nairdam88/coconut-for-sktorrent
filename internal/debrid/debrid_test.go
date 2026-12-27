package debrid

import (
	"os"
	"strings"
	"testing"

	"coconut/internal/testkit"
)

// The page has an explanation and an advice for every limit, in both languages.
func TestPageExplainsLimits(t *testing.T) {
	page, _ := os.ReadFile("../../web/debug.js")
	why := []string{"guest", "account", "own", "guest429", "account429", "own429", "login", "list", "tbrate", "names", "other"}
	for _, x := range tbLimits {
		why = append(why, x)
	}
	for _, x := range rdLimits {
		why = append(why, x)
	}
	for _, x := range why {
		testkit.Want(t, []any{x, strings.Count(string(page), "\n      "+x+": [")}, "["+x+" 2]")
	}
}
