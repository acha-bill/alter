package account

import "regexp"

var SectionCount = len(sections)

// Exports reports whether a section reads from the table.
func Exports(table string) bool {
	from := regexp.MustCompile(`(?i)\b(FROM|JOIN)\s+` + table + `\b`)
	for _, s := range sections {
		if from.MatchString(s.sql) {
			return true
		}
	}
	return false
}
