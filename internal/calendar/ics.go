package calendar

import (
	"bytes"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.girdra.dev/girdra/internal/productivity"
)

// RefreshInterval is the polling period suggested to subscribers, through
// REFRESH-INTERVAL (RFC 7986) and its widespread X-PUBLISHED-TTL equivalent.
// Clients may poll less often (Google Calendar refreshes every few hours).
const RefreshInterval = "PT1H"

// timedEventDuration gives a visible slot to a deadline with a time of day.
const timedEventDuration = "PT30M"

const (
	icsDate     = "20060102"
	icsDateTime = "20060102T150405Z"
	icsLineMax  = 75
)

// RenderOptions are the presentation inputs of a feed that do not come from
// the items themselves.
type RenderOptions struct {
	// BaseURL is the public origin of Girdra, used for item links; empty
	// omits the links.
	BaseURL string
	// UIDDomain qualifies event UIDs so they stay globally unique.
	UIDDomain string
}

// Render writes the feed as an iCalendar document. The output only depends on
// the feed and the events, so identical data yields identical bytes (and the
// same ETag). Only titles, dates, list names and links are published: no
// description, field, amount or comment leaves Girdra through the feed.
func Render(feed Feed, events []Event, options RenderOptions) []byte {
	var out bytes.Buffer

	line := func(name, value string) { writeLine(&out, name+":"+value) }

	line("BEGIN", "VCALENDAR")
	line("VERSION", "2.0")
	line("PRODID", "-//Girdra//Calendar//EN")
	line("CALSCALE", "GREGORIAN")
	line("METHOD", "PUBLISH")
	line("NAME", "Girdra")
	line("X-WR-CALNAME", "Girdra")
	line("X-WR-CALDESC", escapeText("Girdra due dates"))
	writeLine(&out, "REFRESH-INTERVAL;VALUE=DURATION:"+RefreshInterval)
	line("X-PUBLISHED-TTL", RefreshInterval)

	domain := options.UIDDomain
	if domain == "" {
		domain = "girdra"
	}

	baseURL := strings.TrimRight(options.BaseURL, "/")

	for _, event := range events {
		line("BEGIN", "VEVENT")
		line("UID", event.UID+"@"+domain)
		line("DTSTAMP", event.LastModified.UTC().Format(icsDateTime))
		line("LAST-MODIFIED", event.LastModified.UTC().Format(icsDateTime))
		line("SEQUENCE", strconv.FormatUint(event.Sequence, 10))
		line("SUMMARY", escapeText(event.Title))

		if event.AllDay {
			writeLine(&out, "DTSTART;VALUE=DATE:"+event.Due.Format(icsDate))
			writeLine(&out, "DTEND;VALUE=DATE:"+event.Due.AddDate(0, 0, 1).Format(icsDate))
		} else {
			line("DTSTART", event.Due.Format(icsDateTime))
			line("DURATION", timedEventDuration)
		}

		description := event.ListName
		if event.PublicID != "" {
			description = strings.TrimSpace(event.PublicID + " · " + description)
		}

		link := itemURL(baseURL, event)
		if link != "" {
			description += "\n" + link
		}

		line("DESCRIPTION", escapeText(description))

		if link != "" {
			writeLine(&out, "URL;VALUE=URI:"+link)
		}

		if event.ListName != "" {
			line("CATEGORIES", escapeText(event.ListName))
		}

		line("TRANSP", "TRANSPARENT")
		line("STATUS", "CONFIRMED")
		writeAlarm(&out, feed, event)
		line("END", "VEVENT")
	}

	line("END", "VCALENDAR")

	return out.Bytes()
}

func itemURL(baseURL string, event Event) string {
	if baseURL == "" {
		return ""
	}

	if event.PublicID != "" {
		return baseURL + productivity.ItemPath(event.PublicID)
	}

	return ""
}

// alarmTrigger is relative to DTSTART. A date-only event starts at midnight
// in the subscriber's time zone, so "-PT15H" is 9:00 the day before.
func alarmTrigger(feed Feed, event Event) string {
	if event.AllDay {
		switch feed.AllDayReminder {
		case AllDayReminderSameDay:
			return "PT9H"
		case AllDayReminderDayBefore:
			return "-PT15H"
		case AllDayReminderWeekBefore:
			return "-P6DT15H"
		default:
			return ""
		}
	}

	switch feed.TimedReminder {
	case TimedReminderAtTime:
		return "PT0S"
	case TimedReminder15Minutes:
		return "-PT15M"
	case TimedReminder30Minutes:
		return "-PT30M"
	case TimedReminder1Hour:
		return "-PT1H"
	case TimedReminder1Day:
		return "-P1D"
	default:
		return ""
	}
}

func writeAlarm(out *bytes.Buffer, feed Feed, event Event) {
	trigger := alarmTrigger(feed, event)
	if trigger == "" {
		return
	}

	writeLine(out, "BEGIN:VALARM")
	writeLine(out, "ACTION:DISPLAY")
	writeLine(out, "DESCRIPTION:"+escapeText(event.Title))
	writeLine(out, "TRIGGER:"+trigger)
	writeLine(out, "END:VALARM")
}

// escapeText applies the TEXT escaping of RFC 5545 §3.3.11.
func escapeText(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")

	var out strings.Builder

	for _, r := range value {
		switch r {
		case '\\':
			out.WriteString(`\\`)
		case ';':
			out.WriteString(`\;`)
		case ',':
			out.WriteString(`\,`)
		case '\n':
			out.WriteString(`\n`)
		default:
			if r < 0x20 || r == 0x7f {
				continue
			}

			out.WriteRune(r)
		}
	}

	return out.String()
}

// writeLine folds a content line at 75 octets without splitting a UTF-8
// sequence (RFC 5545 §3.1) and ends it with CRLF.
func writeLine(out *bytes.Buffer, value string) {
	limit := icsLineMax

	for len(value) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(value[cut]) {
			cut--
		}

		out.WriteString(value[:cut])
		out.WriteString("\r\n ")

		value = value[cut:]
		limit = icsLineMax - 1
	}

	out.WriteString(value)
	out.WriteString("\r\n")
}
