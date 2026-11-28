package notify

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const ellipsis = "…"

// TruncateBytes truncates s to at most max bytes on a UTF-8 character boundary.
//
// WeChat Work markdown has a 4096-byte hard cap. Cutting mid-rune produces
// illegal UTF-8 that platforms reject or garble. Walk back to a rune start
// (utf8.RuneStart). max<=0 means unlimited. An ellipsis is appended unless
// max is too small to hold it.
func TruncateBytes(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	budget := max - len(ellipsis)
	suffix := ellipsis
	if budget < 0 {
		budget = max
		suffix = ""
	}
	cut := budget
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + suffix
}

// OneLine collapses whitespace to a single line, then truncates by rune count.
// Used for IM title lines. max<=0 means unlimited.
func OneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	return TruncateRunes(s, max)
}

// TruncateRunes truncates s to at most max runes (not bytes), appending an
// ellipsis when truncated. max<=0 means unlimited.
//
// Prefer TruncateBytes for WeChat Work (byte cap) and TruncateRunes for
// Telegram (character cap).
func TruncateRunes(s string, max int) string {
	if max <= 0 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max <= 1 {
		return string(runes[:max])
	}
	return string(runes[:max-1]) + ellipsis
}

// TruncateHTML truncates an HTML fragment by rune count without leaving a
// half-open tag. After rune truncation, if a trailing `<` has no matching `>`,
// cut back before that `<`. Also backs off a truncated HTML entity (`&...`
// without `;`) so strict parsers do not reject the whole message.
func TruncateHTML(s string, max int) string {
	if max <= 0 || len([]rune(s)) <= max {
		return s
	}
	cut := TruncateRunes(s, max)
	if lt := strings.LastIndex(cut, "<"); lt >= 0 && !strings.Contains(cut[lt:], ">") {
		cut = cut[:lt]
	}
	if amp := strings.LastIndex(cut, "&"); amp >= 0 && !strings.Contains(cut[amp:], ";") {
		cut = cut[:amp]
	}
	return cut
}

// packItemCount returns how many whole items fit in budget for digest messages.
// Truncating mid-item would hide findings while still marking deliveries sent.
// maxSize<=0 means unlimited; reserve is for header/footer; size is the
// platform metric (bytes vs runes); render produces each item's text.
// Always returns at least 1 when items remain so one oversized finding cannot
// stall the batch forever.
func packItemCount(items []Item, maxSize, reserve int, footer string, size func(string) int, render func(Item, int) string) int {
	if maxSize <= 0 {
		return len(items)
	}
	budget := maxSize - reserve - size(footer)
	if budget < 0 {
		budget = 0
	}
	used := 0
	for i, it := range items {
		used += size(render(it, i))
		if used > budget && i > 0 {
			return i
		}
	}
	return len(items)
}

func byteSize(s string) int { return len(s) }
func runeSize(s string) int { return utf8.RuneCountInString(s) }

// assetLine renders assets as one display line; when over limit, shows the
// first limit entries plus a total count.
func assetLine(assets []string, limit int) string {
	if len(assets) == 0 {
		return ""
	}
	if limit <= 0 || len(assets) <= limit {
		return strings.Join(assets, ", ")
	}
	return strings.Join(assets[:limit], ", ") + fmt.Sprintf(" … (%d total)", len(assets))
}

// itoa is a short alias for strconv.Itoa used when concatenating display text.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
