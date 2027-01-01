//go:build (linux || openbsd || freebsd || netbsd) && !android && !wasm && !js && !tamago && !noos

package dialog

import (
	"os"
	"os/exec"

	"github.com/rymdport/portal/openuri"

	"fyne.io/fyne/v2"
	intdriver "fyne.io/fyne/v2/internal/driver"
)

// shareEmailFiles returns a function that starts an email with the files attached,
// or nil if the tool we need for this is not installed.
func shareEmailFiles(content fyne.ShareContent) func() error {
	const cmdName = "xdg-email"
	if _, err := exec.LookPath(cmdName); err != nil {
		return nil
	}

	return func() error {
		paths, err := intdriver.ShareFilePaths(content.Files, false)
		if err != nil {
			return err
		}

		var args []string
		if content.Title != "" {
			args = append(args, "--subject", content.Title)
		}
		if body := intdriver.ShareText(content); body != "" {
			args = append(args, "--body", body)
		}
		for _, path := range paths {
			args = append(args, "--attach", path)
		}

		cmd := exec.Command(cmdName, args...) //gosec:disable G204 -- The content to share is chosen by the app, each value is passed as a single argument.
		return cmd.Start()
	}
}

// shareOpenWith returns a function that asks the user for an app to open the shared file with.
// The desktop portal opens one file at a time, so this is nil unless there is a single file.
func shareOpenWith(content fyne.ShareContent) func() error {
	if len(content.Files) != 1 {
		return nil
	}

	return func() error {
		paths, err := intdriver.ShareFilePaths(content.Files, false)
		if err != nil {
			return err
		}

		file, err := os.Open(paths[0]) //gosec:disable G304 -- the file to share is chosen by the app
		if err != nil {
			return err
		}
		defer file.Close()

		return openuri.OpenFile("", file.Fd(), &openuri.Options{Ask: true})
	}
}
