//go:build !ci && !android && !ios && !wasm && !test_web_driver && !tinygo

package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestQuotePowerShell(t *testing.T) {
	assert.Equal(t, `''`, quotePowerShell(""))
	assert.Equal(t, `'normal'`, quotePowerShell("normal"))
	assert.Equal(t, `'isn''t'`, quotePowerShell("isn't"))
	assert.Equal(t, `'"mine"'`, quotePowerShell(`"mine"`))
	assert.Equal(t, "'two\nlines'", quotePowerShell("two\nlines"))
	assert.Equal(t, "'nul'", quotePowerShell("n\x00ul"))

	// nothing is expanded inside a single quoted literal
	assert.Equal(t, "'$(calc.exe) $env:USERPROFILE `n'", quotePowerShell("$(calc.exe) $env:USERPROFILE `n"))
	assert.Equal(t, `'''; calc.exe; '''`, quotePowerShell(`'; calc.exe; '`))

	// typographic quotes also terminate a PowerShell string
	assert.Equal(t, "'‘‘’’‚‚‛‛'", quotePowerShell("‘’‚‛"))
	assert.Equal(t, "'’’; calc.exe; ‘‘'", quotePowerShell("’; calc.exe; ‘"))
}

func TestNotificationTemplate_Quoted(t *testing.T) {
	payload := `x" + $(calc.exe) + '; calc.exe; '`
	script := fmt.Sprintf(notificationTemplate, quotePowerShell("title"), quotePowerShell(payload),
		quotePowerShell("file:///icon.png"), false, quotePowerShell("app.id"))

	assert.True(t, strings.Contains(script, `$content = 'x" + $(calc.exe) + ''; calc.exe; '''`+"\n"))
	assert.NotContains(t, script, "%!")
}
