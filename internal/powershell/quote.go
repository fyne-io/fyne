package powershell

import "strings"

// Quote returns a PowerShell single-quoted string literal. In this form,
// dollar signs, backticks and double quotes are data; only single quotes
// need to be doubled.
func Quote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
