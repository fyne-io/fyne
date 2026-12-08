//go:build (linux || openbsd || freebsd || netbsd) && !android

package dialog

import (
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/storage"
	"github.com/stretchr/testify/assert"
)

func TestFavoriteLocations(t *testing.T) {
	favoriteLocations, _ := getFavoriteLocations()

	// This is a map containing the base name
	// of every key that should be in favoriteLocations
	expected := map[string]string{
		"Home":      "",
		"Documents": "Documents",
		"Downloads": "Downloads",
	}

	homeDir, err := os.UserHomeDir()
	assert.NoError(t, err)
	homeURI := storage.NewFileURI(homeDir)

	for name, subdir := range expected {
		fav, ok := favoriteLocations[name]
		if !ok {
			continue
		}

		if subdir == "" {
			assert.Equal(t, homeURI.String(), fav.String())
		}
	}
}

func TestFavoriteLocations_SkipsMissingFolders(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	// Desktop is missing. Documents and Downloads, which follow it in the
	// favorites order, exist and must still be listed.
	for _, name := range []string{"Documents", "Downloads"} {
		assert.NoError(t, os.Mkdir(filepath.Join(home, name), 0o755))
	}

	favoriteLocations, err := getFavoriteLocations()
	assert.NoError(t, err)

	assert.Contains(t, favoriteLocations, "Home")
	assert.NotContains(t, favoriteLocations, "Desktop")
	for _, name := range []string{"Documents", "Downloads"} {
		if assert.Contains(t, favoriteLocations, name) {
			assert.Equal(t, storage.NewFileURI(filepath.Join(home, name)).String(), favoriteLocations[name].String())
		}
	}
}
