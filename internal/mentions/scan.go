package mentions

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// mention is one @handle in a body: the byte range of the handle without its
// "@".
type mention struct{ start, end int }

// span is a byte range of the body.
type span struct{ start, end int }

// scan finds the @handles that GitHub would turn into mentions: not inside a
// fenced code block, a code span, a link destination or an autolink, not
// escaped, not in the middle of a word (an email address), and not a team
// (@organization/team), which is left to GitHub.
func scan(body string) []mention {
	var found []mention
	for _, bounds := range proseSpans(body) {
		found = append(found, scanProse(body, bounds)...)
	}
	return found
}

// proseSpans cuts out the fenced code blocks. A fence left open runs to the
// end of the body, as on GitHub.
func proseSpans(body string) []span {
	var spans []span
	var fenceCharacter byte
	var fenceLength int
	proseStart, offset := 0, 0
	for _, line := range strings.SplitAfter(body, "\n") {
		character, length, rest := fenceOf(line)
		switch {
		case fenceLength == 0 && length >= 3:
			spans = append(spans, span{proseStart, offset})
			fenceCharacter, fenceLength = character, length
		case fenceLength > 0 && character == fenceCharacter && length >= fenceLength && strings.TrimSpace(rest) == "":
			fenceLength = 0
			proseStart = offset + len(line)
		}
		offset += len(line)
	}
	if fenceLength == 0 {
		spans = append(spans, span{proseStart, len(body)})
	}
	return spans
}

// fenceOf reports the fence character and run length at the start of the
// line (after at most three spaces), and what follows the run.
func fenceOf(line string) (character byte, length int, rest string) {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 || trimmed == "" || (trimmed[0] != '`' && trimmed[0] != '~') {
		return 0, 0, ""
	}
	character = trimmed[0]
	length = runLength(trimmed, 0, character)
	rest = trimmed[length:]
	if character == '`' && strings.Contains(rest, "`") {
		// A backtick fence's info string has no backtick: this is a code span.
		return 0, 0, ""
	}
	return character, length, rest
}

func runLength(text string, start int, character byte) int {
	length := 0
	for start+length < len(text) && text[start+length] == character {
		length++
	}
	return length
}

// scanProse finds the mentions in one stretch of text outside fenced blocks.
func scanProse(body string, bounds span) []mention {
	text := body[bounds.start:bounds.end]
	var found []mention
	for i := 0; i < len(text); {
		switch {
		case text[i] == '`':
			i = skipCodeSpan(text, i)
		case text[i] == '<':
			i = skipAutolink(text, i)
		case strings.HasPrefix(text[i:], "]("):
			i = skipDestination(text, i)
		case text[i] == '@':
			var ok bool
			var item mention
			item, i, ok = mentionAt(text, i)
			if ok {
				item.start += bounds.start
				item.end += bounds.start
				found = append(found, item)
			}
		default:
			i++
		}
	}
	return found
}

// skipCodeSpan returns the index after the code span that opens at i, or
// after the backticks alone when nothing closes it.
func skipCodeSpan(text string, i int) int {
	length := runLength(text, i, '`')
	for j := i + length; j < len(text); {
		if text[j] != '`' {
			j++
			continue
		}
		closing := runLength(text, j, '`')
		if closing == length {
			return j + closing
		}
		j += closing
	}
	return i + length
}

// skipAutolink returns the index after "<...>" when it holds no white space,
// else i+1.
func skipAutolink(text string, i int) int {
	end := strings.IndexAny(text[i:], "> \t\r\n")
	if end > 0 && text[i+end] == '>' {
		return i + end + 1
	}
	return i + 1
}

// skipDestination returns the index after the ")" that closes the link
// destination "](...", or i+2 when the line ends first.
func skipDestination(text string, i int) int {
	end := strings.IndexAny(text[i:], ")\n")
	if end > 0 && text[i+end] == ')' {
		return i + end + 1
	}
	return i + 2
}

// mentionAt reads the handle after the "@" at i. It returns the index to
// continue from and whether a mention was found.
func mentionAt(text string, at int) (item mention, next int, ok bool) {
	next = at + 1
	if previous, size := utf8.DecodeLastRuneInString(text[:at]); size > 0 && (unicode.IsLetter(previous) || unicode.IsDigit(previous) || strings.ContainsRune(`/.@-+\_`, previous)) {
		return mention{}, next, false // inside a word, an email address or a URL, or escaped
	}
	if next < len(text) && text[next] == '-' {
		return mention{}, next, false // a login does not start with a hyphen
	}
	end := next
	for end < len(text) && isHandleByte(text[end]) {
		end++
	}
	handleEnd := end
	for handleEnd > next && text[handleEnd-1] == '-' {
		handleEnd--
	}
	if handleEnd == next {
		return mention{}, next, false
	}
	if following, _ := utf8.DecodeRuneInString(text[end:]); end < len(text) && (unicode.IsLetter(following) || unicode.IsDigit(following)) {
		return mention{}, end, false // not ASCII, so not a login
	}
	if strings.HasPrefix(text[end:], "/") && end+1 < len(text) && isHandleByte(text[end+1]) {
		return mention{}, end, false // @organization/team
	}
	return mention{start: next, end: handleEnd}, handleEnd, true
}

func isHandleByte(character byte) bool {
	return character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9' || character == '-' || character == '_'
}
