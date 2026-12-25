package cmd

import (
	"strings"
)

// parseWingetTable reads the list that winget upgrade prints, which has no other form.
// Its words are translated and its columns move, so this goes by the line of dashes and
// then counts from the right, because only names have spaces in them:
//
//	Name            Id            Version  Available
//	------------------------------------------------
//	PuTTY release   PuTTY.PuTTY   0.81     0.83
func parseWingetTable(text string) []upgrade {
	var found []upgrade
	columns, before := 0, ""
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
		line = strings.TrimSpace(line)
		if len(line) > 10 && strings.Trim(line, "-") == "" {
			columns = len(strings.Fields(before))
			continue
		}
		before = line
		if columns < 4 {
			continue
		}
		// "< 1.2" means older than 1.2.
		fields := strings.Fields(strings.ReplaceAll(line, " < ", " <"))
		if columns > 4 && len(fields) > 4 {
			fields = fields[:len(fields)-(columns-4)] // where it comes from
		}
		n := len(fields)
		if n < 4 || !strings.Contains(fields[n-3], ".") {
			// The table is over. A second one has apps that are only updated by name.
			if len(found) > 0 {
				break
			}
			continue
		}
		id := fields[n-3]
		name := catalogName(id)
		if name == id {
			name = strings.Join(fields[:n-3], " ")
		}
		found = append(found, upgrade{name: name, ids: []string{id}, from: fields[n-2], to: fields[n-1]})
	}
	return found
}

// wingetID is how to ask for an ID. winget cuts long ones short with …, and then the
// part that's left has to do.
func wingetID(id string) []string {
	if cut, ok := strings.CutSuffix(id, "…"); ok {
		return []string{cut}
	}
	return []string{id, "--exact"}
}
