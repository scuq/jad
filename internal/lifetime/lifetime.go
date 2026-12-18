// Package lifetime parses the ends that a user can give an egress rule or a
// secret grant.
package lifetime

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrBad reports a lifetime that is not one of Names.
var ErrBad = errors.New("lifetime is not valid")

// Names are the lifetimes that a user can choose.
var Names = []string{"5m", "15m", "1h", "stop", "permanent"}

// Parse turns a lifetime into an end. "stop" ends at the stop of the
// container. "permanent" has no end.
func Parse(s string, now time.Time) (until time.Time, untilStop bool, err error) {
	switch s {
	case "5m", "15m", "1h":
		d, _ := time.ParseDuration(s)
		return now.Add(d), false, nil
	case "stop":
		return time.Time{}, true, nil
	case "permanent":
		return time.Time{}, false, nil
	}
	return time.Time{}, false, fmt.Errorf("%w: %q (use %s)", ErrBad, s, strings.Join(Names, ", "))
}
