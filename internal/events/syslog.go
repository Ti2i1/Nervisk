// Package events accepts explicitly configured management notifications.
package events

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

var (
	priority  = regexp.MustCompile(`^<([0-9]{1,3})>(.*)$`)
	bsdHeader = regexp.MustCompile(`^(?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec) [ 0-3][0-9] [0-2][0-9]:[0-5][0-9]:[0-6][0-9] [^ ]+ (.*)$`)
	tag       = regexp.MustCompile(`^([a-zA-Z0-9_.-]{1,48})(?:\[[0-9]+\])?:\s*(.*)$`)
	// Best effort only. Administrators must avoid forwarding confidential logs.
	secret = regexp.MustCompile(`(?i)\b(password|passwd|passphrase|token|secret|community|authorization|api[_-]?key)\b\s*[:=]\s*.*`)
)
var facilities = []string{"kern", "user", "mail", "daemon", "auth", "syslog", "printer", "news", "uucp", "clock", "authpriv", "ftp", "ntp", "audit", "alert", "clock2", "local0", "local1", "local2", "local3", "local4", "local5", "local6", "local7"}

func clean(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	s = secret.ReplaceAllString(s, "$1=[entfernt]")
	if len(s) > limit {
		s = s[:limit]
		for !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
	}
	return s
}

// Discard structured data, which may contain personal fields, rather than
// trusting a header hostname, timestamp or structured-data identifier.
func body5424(s string) (string, bool) {
	if s == "-" {
		return "", true
	}
	if msg, ok := strings.CutPrefix(s, "- "); ok {
		return msg, true
	}
	for len(s) > 0 && s[0] == '[' {
		end := 0
		for i := 1; i < len(s); i++ {
			if s[i] == '\\' {
				i++
				continue
			}
			if s[i] == ']' {
				end = i + 1
				break
			}
		}
		if end == 0 {
			return "", false
		}
		s = s[end:]
		if s == "" {
			return "", true
		}
		if s[0] == ' ' {
			return s[1:], true
		}
	}
	return "", false
}

func parseSyslog(data []byte) (core.Event, bool) {
	var out core.Event
	if !utf8.Valid(data) {
		return out, false
	}
	plain := strings.TrimSpace(strings.NewReplacer("\n", " ", "\r", " ").Replace(string(data)))
	parts := priority.FindStringSubmatch(plain)
	if len(parts) != 3 {
		return out, false
	}
	pri, _ := strconv.Atoi(parts[1])
	if pri > 191 {
		return out, false
	}
	topic := facilities[pri>>3]
	message := parts[2]
	if strings.HasPrefix(message, "1 ") {
		fields := strings.SplitN(message, " ", 7)
		if len(fields) != 7 {
			return out, false
		}
		if fields[3] != "-" {
			topic += " · " + fields[3]
		}
		if fields[5] != "-" {
			topic += " · " + fields[5]
		}
		var ok bool
		message, ok = body5424(fields[6])
		if !ok {
			return out, false
		}
		if message == "" && fields[5] != "-" {
			message = fields[5]
		}
	} else {
		if header := bsdHeader.FindStringSubmatch(message); len(header) == 2 {
			message = header[1]
		}
		if label := tag.FindStringSubmatch(message); len(label) == 3 {
			topic += " · " + label[1]
			message = label[2]
		}
	}
	out = core.Event{Kind: "syslog", Severity: pri % 8, Topic: clean(topic, 100), Message: clean(message, 1024)}
	return out, out.Message != ""
}
