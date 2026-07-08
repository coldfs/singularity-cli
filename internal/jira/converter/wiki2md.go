package converter

import (
	"regexp"
	"strings"
)

// WikiToMarkdown converts Jira wiki markup to Markdown.
func WikiToMarkdown(wiki string) string {
	if wiki == "" {
		return ""
	}

	lines := strings.Split(wiki, "\n")
	var result []string
	var inCode bool
	var inNoformat bool
	var inQuote bool

	for _, line := range lines {
		// Handle {code} blocks
		if !inCode && !inNoformat {
			if m := reCodeStart.FindStringSubmatch(line); m != nil {
				inCode = true
				lang := m[1]
				result = append(result, "```"+lang)
				continue
			}
		}
		if inCode {
			if reCodeEnd.MatchString(line) {
				inCode = false
				result = append(result, "```")
				continue
			}
			result = append(result, line)
			continue
		}

		// Handle {noformat} blocks
		if !inNoformat {
			if reNoformatStart.MatchString(line) {
				inNoformat = true
				result = append(result, "```")
				continue
			}
		}
		if inNoformat {
			if reNoformatEnd.MatchString(line) {
				inNoformat = false
				result = append(result, "```")
				continue
			}
			result = append(result, line)
			continue
		}

		// Handle {quote} blocks
		if !inQuote && reQuoteStart.MatchString(line) {
			inQuote = true
			continue
		}
		if inQuote {
			if reQuoteEnd.MatchString(line) {
				inQuote = false
				continue
			}
			result = append(result, "> "+convertInline(line))
			continue
		}

		// Block-level conversions
		line = convertBlock(line)
		result = append(result, line)
	}

	return strings.Join(result, "\n")
}

var (
	reCodeStart    = regexp.MustCompile(`^\{code(?::([a-zA-Z0-9_+-]*))?(?:\|[^}]*)?\}$`)
	reCodeEnd      = regexp.MustCompile(`^\{code\}$`)
	reNoformatStart = regexp.MustCompile(`^\{noformat\}$`)
	reNoformatEnd   = regexp.MustCompile(`^\{noformat\}$`)
	reQuoteStart   = regexp.MustCompile(`^\{quote\}$`)
	reQuoteEnd     = regexp.MustCompile(`^\{quote\}$`)

	reHeading      = regexp.MustCompile(`^h([1-6])\.\s+(.*)$`)
	reUnordered    = regexp.MustCompile(`^(\*+)\s+(.*)$`)
	reOrdered      = regexp.MustCompile(`^(#+)\s+(.*)$`)
	reHorizontal   = regexp.MustCompile(`^----$`)
	reBlockquote   = regexp.MustCompile(`^bq\.\s+(.*)$`)
	reTableHeader  = regexp.MustCompile(`^\|\|.+\|\|\s*$`)

	// Inline patterns
	reBold          = regexp.MustCompile(`\*(\S[^*]*?\S|\S)\*`)
	reItalic        = regexp.MustCompile(`(?:^|(?P<pre>\s|[^\p{L}\p{N}]))_(\S[^_]*?\S|\S)_(?:$|(?P<post>\s|[^\p{L}\p{N}]))`)
	reStrikethrough = regexp.MustCompile(`(?:^|(?P<pre>\s|[^\p{L}\p{N}]))-(\S[^-]*?\S|\S)-(?:$|(?P<post>\s|[^\p{L}\p{N}]))`)
	reMonospace     = regexp.MustCompile(`\{\{(.+?)\}\}`)
	reLinkTextURL   = regexp.MustCompile(`\[([^|]+?)\|([^\]]+?)\]`)
	reLinkURL       = regexp.MustCompile(`\[([^\]|]+?)\]`)
	reImage         = regexp.MustCompile(`!([^!\s]+?)!`)
)

func convertBlock(line string) string {
	// Headings: h1. text → # text
	if m := reHeading.FindStringSubmatch(line); m != nil {
		level := m[1][0] - '0'
		prefix := strings.Repeat("#", int(level))
		return prefix + " " + convertInline(m[2])
	}

	// Horizontal rule
	if reHorizontal.MatchString(line) {
		return "---"
	}

	// Block quote: bq. text → > text
	if m := reBlockquote.FindStringSubmatch(line); m != nil {
		return "> " + convertInline(m[1])
	}

	// List markers may be authored with leading spaces; ignore them so items
	// render consistently. Nesting depth comes from the marker count.
	listLine := strings.TrimLeft(line, " \t")

	// Unordered list: * item, ** item
	if m := reUnordered.FindStringSubmatch(listLine); m != nil {
		depth := len(m[1])
		indent := strings.Repeat("  ", depth-1)
		return indent + "- " + convertInline(m[2])
	}

	// Ordered list: # item, ## item
	if m := reOrdered.FindStringSubmatch(listLine); m != nil {
		depth := len(m[1])
		indent := strings.Repeat("   ", depth-1)
		return indent + "1. " + convertInline(m[2])
	}

	// Table header row: ||h1||h2||
	if reTableHeader.MatchString(line) {
		return convertTableHeaderRow(line)
	}

	// Table data row: |c1|c2|
	if strings.HasPrefix(line, "|") && strings.HasSuffix(strings.TrimSpace(line), "|") {
		return convertTableDataRow(line)
	}

	return convertInline(line)
}

func convertTableHeaderRow(line string) string {
	line = strings.TrimSpace(line)
	// Remove leading and trailing ||
	line = strings.TrimPrefix(line, "||")
	line = strings.TrimSuffix(line, "||")
	cells := strings.Split(line, "||")

	for i, c := range cells {
		cells[i] = strings.TrimSpace(c)
	}

	header := "| " + strings.Join(cells, " | ") + " |"
	sep := "|"
	for range cells {
		sep += " --- |"
	}

	return header + "\n" + sep
}

func convertTableDataRow(line string) string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	line = strings.TrimSuffix(line, "|")
	cells := strings.Split(line, "|")

	for i, c := range cells {
		cells[i] = strings.TrimSpace(c)
	}

	return "| " + strings.Join(cells, " | ") + " |"
}

func convertInline(text string) string {
	// Monospace first (to avoid conflicts with other patterns)
	text = reMonospace.ReplaceAllString(text, "`$1`")

	// Links: [text|url] → [text](url)
	text = reLinkTextURL.ReplaceAllString(text, "[$1]($2)")

	// Links: [url] → <url>
	text = reLinkURL.ReplaceAllString(text, "<$1>")

	// Images: !image.png! → ![](image.png)
	text = reImage.ReplaceAllString(text, "![]($1)")

	// Bold: *text* → **text**
	text = reBold.ReplaceAllString(text, "**$1**")

	// Italic: _text_ → *text*
	text = reItalic.ReplaceAllString(text, "${pre}*$2*${post}")

	// Strikethrough: -text- → ~~text~~
	text = reStrikethrough.ReplaceAllString(text, "${pre}~~$2~~${post}")

	return text
}
