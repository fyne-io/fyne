package powershell

import "testing"

func TestQuote(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "plain", value: "notification", want: "'notification'"},
		{name: "single quote", value: "it's ready", want: "'it''s ready'"},
		{name: "expression", value: "$(calc.exe)", want: "'$(calc.exe)'"},
		{name: "backtick", value: "`$env:PATH", want: "'`$env:PATH'"},
		{name: "double quotes", value: `"quoted"`, want: "'\"quoted\"'"},
		{name: "curly double quote", value: "“quoted”", want: "'“quoted”'"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Quote(tt.value); got != tt.want {
				t.Fatalf("Quote(%q) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}
