package dialog

import (
	"log"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/storage"

	"github.com/FyshOS/fancyfs"
)

// TestMain keeps the file dialogs in folders that we control. The icons load
// image previews in the background and refresh once they are ready, which the
// test driver would run on that goroutine while a test is using the widgets.
// Previews that are already known are used directly, so we load the ones in
// testdata before starting and point the home folder somewhere without images.
func TestMain(m *testing.M) {
	root, err := os.MkdirTemp("", "fyne-dialog-test")
	if err != nil {
		log.Fatalln("Could not create a home folder for the tests:", err)
	}
	home := filepath.Join(root, "home") // the parent is listed as well, so it is ours too
	for _, name := range append(getFavoritesOrder(), ".config") {
		if err = os.MkdirAll(filepath.Join(home, name), 0o755); err != nil {
			log.Fatalln("Could not create a home folder for the tests:", err)
		}
	}
	for _, env := range []string{"HOME", "USERPROFILE"} {
		_ = os.Setenv(env, home)
	}
	_ = os.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	if err = loadPreviews("testdata"); err != nil {
		log.Fatalln("Could not load the previews in testdata:", err)
	}

	code := m.Run()
	_ = os.RemoveAll(root)
	os.Exit(code)
}

// loadPreviews reads the preview of every file in dir, under both the relative
// and the absolute path as the tests open it each way.
func loadPreviews(dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		for _, parent := range []string{dir, abs} {
			// files without a preview report that as an error, which is fine
			_, _ = fancyfs.DetailsForFile(storage.NewFileURI(filepath.Join(parent, entry.Name())))
		}
	}
	return nil
}
