package pair

import (
	"strings"
	"time"
	"unicode"
)

// The inviter is the sole writer. Generation changes on reset so a delayed
// reply can't reopen the previous round. Concurrent declines are compatible.
type round struct {
	Host       string
	Guest      string
	Expires    int64
	Generation uint64
}

func (r *round) reset() {
	*r = round{Host: "idle", Guest: "idle", Generation: r.Generation + 1}
}

func (r *round) expire(now time.Time) bool {
	if r.Expires == 0 || now.Unix() < r.Expires {
		return false
	}
	r.reset()
	return true
}

func (r *round) apply(now time.Time, host bool, action string) bool {
	if action == "clear" {
		if r.Expires == 0 {
			return false
		}
		r.reset()
		return true
	}
	me, other := &r.Host, r.Guest
	if !host {
		me, other = &r.Guest, r.Host
	}
	if (action != "going" && action != "busy") || *me == action || other == "going" {
		return false
	}
	*me = action
	if r.Expires == 0 {
		r.Expires = now.Add(time.Minute).Unix()
	}
	return true
}

// Bound the note before sending it over the wire and before displaying it.
const MaxNoteLength = 96

func closingNote(action, text string) string {
	if action != "clear" {
		return ""
	}
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
	chars := []rune(strings.TrimSpace(text))
	if len(chars) > MaxNoteLength {
		chars = chars[:MaxNoteLength]
	}
	return strings.TrimSpace(string(chars))
}

func notice(name, action, note string) string {
	switch action {
	case "clear":
		if note != "" {
			return name + " · " + note
		}
	case "going":
		return "notice.going"
	case "busy":
		return "notice.busy"
	}
	return ""
}
