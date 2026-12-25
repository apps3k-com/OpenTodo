// Package taskkey reads and writes task keys (OpenSpec change task-keys): a
// project's key and a number, "OT-12". The web's twin is
// web/src/lib/taskKey.ts; both run taskkey.vectors.json.
package taskkey

import (
	"regexp"
	"strconv"
	"strings"
)

// MaxNumber is the largest number a key can hold (nine digits).
const MaxNumber = 999_999_999

var (
	prefixRe = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}$`)
	keyRe    = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9]{1,9})-([1-9][0-9]{0,8})$`)
)

// ValidPrefix reports whether p can be a project's key: 2 to 10 of A-Z and
// 0-9, a letter first. GH is GitHub's own (GH-12 is its issue 12).
func ValidPrefix(p string) bool { return p != "GH" && prefixRe.MatchString(p) }

// Parse splits a task key written in any case into the project's key (upper
// case) and the number.
func Parse(s string) (prefix string, number int64, ok bool) {
	m := keyRe.FindStringSubmatch(s)
	if m == nil {
		return "", 0, false
	}
	prefix = strings.ToUpper(m[1])
	if !ValidPrefix(prefix) {
		return "", 0, false
	}
	number, err := strconv.ParseInt(m[2], 10, 64)
	return prefix, number, err == nil
}

// Format writes a task key.
func Format(prefix string, number int64) string {
	return prefix + "-" + strconv.FormatInt(number, 10)
}

// Entry is one number a task has or had: in which project, and which.
type Entry struct {
	Project string
	Number  int64
}

// String is the entry as the task field `numbers` stores it: "<project id>:<n>".
func (e Entry) String() string { return e.Project + ":" + strconv.FormatInt(e.Number, 10) }

// ParseEntry reads one entry of the task field `numbers`. A project id may
// hold a colon itself, so the last one separates.
func ParseEntry(s string) (Entry, bool) {
	i := strings.LastIndexByte(s, ':')
	if i <= 0 {
		return Entry{}, false
	}
	n, err := strconv.ParseInt(s[i+1:], 10, 64)
	if err != nil || n < 1 || n > MaxNumber || s[i+1:] != strconv.FormatInt(n, 10) {
		return Entry{}, false
	}
	return Entry{Project: s[:i], Number: n}, true
}
