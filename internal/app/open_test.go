package app

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"fyne.io/fyne/v2/storage"
)

func TestPositionalArguments(t *testing.T) {
	assert.Equal(t, []string{"a.txt", "b.txt"}, positionalArguments([]string{"a.txt", "b.txt"}))
	assert.Nil(t, positionalArguments([]string{"-port", "8080", "a.txt"}))
	assert.Nil(t, positionalArguments([]string{"a.txt", "--verbose"}))
	assert.Nil(t, positionalArguments([]string{"-psn_0_12345"}))
	assert.Empty(t, positionalArguments(nil))
}

func TestURIsFromArguments(t *testing.T) {
	abs, err := filepath.Abs("doc.txt")
	require.NoError(t, err)

	uris := URIsFromArguments([]string{"doc.txt", "", "https://fyne.io/page", abs})
	require.Len(t, uris, 3)
	assert.Equal(t, storage.NewFileURI(abs).String(), uris[0].String())
	assert.Equal(t, "https://fyne.io/page", uris[1].String())
	assert.Equal(t, storage.NewFileURI(abs).String(), uris[2].String())

	assert.Empty(t, URIsFromArguments(nil))
}
