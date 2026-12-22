package wording

import (
	"regexp"
	"strings"
)

var (
	fence     = regexp.MustCompile("^\\s*(```+|~~~+)")
	heading   = regexp.MustCompile(`^#{1,6}\s+`)
	quote     = regexp.MustCompile(`^(?:>\s?)+`)
	bullet    = regexp.MustCompile(`^[-*+]\s+(?:\[[ xX]\]\s+)?`)
	ruler     = regexp.MustCompile(`^(?:(?:-\s*){3,}|(?:\*\s*){3,}|(?:_\s*){3,}|=+)$`)
	tableRule = regexp.MustCompile(`^\|?\s*:?-+:?\s*(?:\|\s*:?-+:?\s*)*\|?$`)
	link      = regexp.MustCompile(`!?\[([^\]]*)\]\([^)\s]*(?:\s+"[^"]*")?\)`)
	code      = regexp.MustCompile("`+([^`]+)`+")
	strong    = regexp.MustCompile(`(?:\*\*|__|~~)([^\s*_~](?:.*?[^\s*_~])?)(?:\*\*|__|~~)`)
	emphasis  = regexp.MustCompile(`(^|[\s(])[*_]([^\s*_](?:[^*_]*[^\s*_])?)[*_]($|[\s).,;:!?])`)
)

// Plain is an agent's answer without its Markdown, in one paragraph: what a
// voice can read and a small window can show.
func Plain(answer string) string {
	var out []string
	inCode := false
	for line := range strings.Lines(answer) {
		line = strings.TrimSpace(line)
		if fence.MatchString(line) {
			inCode = !inCode
			continue
		}
		if !inCode {
			line = plainLine(line)
		}
		if line = OneLine(line); line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, " ")
}

func plainLine(line string) string {
	line = quote.ReplaceAllString(line, "")
	if ruler.MatchString(line) || strings.Contains(line, "-") && tableRule.MatchString(line) {
		return ""
	}
	line = heading.ReplaceAllString(line, "")
	line = bullet.ReplaceAllString(line, "• ")
	if strings.HasPrefix(line, "|") && strings.HasSuffix(line, "|") && len(line) > 2 {
		cells := strings.Split(strings.Trim(line, "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		line = strings.Join(cells, " · ")
	}
	line = link.ReplaceAllString(line, "$1")
	line = strong.ReplaceAllString(line, "$1")
	line = emphasis.ReplaceAllString(line, "$1$2$3")
	return code.ReplaceAllString(line, "$1")
}
