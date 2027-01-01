package driver

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
)

// ShareFolderName is the name of the folder, inside the temporary directory,
// that holds the copies of files that are being shared.
const ShareFolderName = "fyne-share"

// shareFileLife is how long the copy of a shared file is kept, the app that receives
// it may read the content some time after the share was requested.
const shareFileLife = 24 * time.Hour

const (
	// shareMimeAny is the mime type that matches a file of any type.
	shareMimeAny = "*/*"

	// the copies of shared files are private to this user
	shareFolderMode os.FileMode = 0o700
	shareFileMode   os.FileMode = 0o600
)

// NativeSharer is implemented by windows that may be able to present the share
// user interface of the operating system.
type NativeSharer interface {
	// ShowNativeShare asks the system to present its share options for the content.
	// It returns false if no system interface is available, in which case the caller
	// should present an alternative.
	ShowNativeShare(content fyne.ShareContent, anchorPos fyne.Position, anchorSize fyne.Size) bool
}

// ShareText returns the plain text representation of the content for systems that
// accept a single string, the text followed by the link when both are set.
func ShareText(content fyne.ShareContent) string {
	if content.URL == nil {
		return content.Text
	}
	if content.Text == "" {
		return content.URL.String()
	}
	return content.Text + "\n" + content.URL.String()
}

// ShareAnchorFraction converts an anchor in canvas coordinates to fractions of the
// canvas size, so that native code can map it without knowing the canvas scale.
func ShareAnchorFraction(c fyne.Canvas, pos fyne.Position, size fyne.Size) (x, y, w, h float32) {
	full := c.Size()
	if full.Width <= 0 || full.Height <= 0 {
		return 0.5, 0.5, 0, 0
	}
	return pos.X / full.Width, pos.Y / full.Height, size.Width / full.Width, size.Height / full.Height
}

// ShareHasContent returns true if there is something in the content that can be shared.
func ShareHasContent(content fyne.ShareContent) bool {
	return content.Text != "" || content.URL != nil || len(content.Files) > 0
}

// ShareFileName returns the name that a shared file should be given.
func ShareFileName(file fyne.URI) string {
	name := filepath.Base(filepath.FromSlash(file.Name()))
	if name == "" || name == "." || name == ".." || name == string(filepath.Separator) {
		return "file"
	}
	return name
}

// ShareFileMimeType returns the most specific mime type that describes all of the files.
func ShareFileMimeType(files []fyne.URI) string {
	common := ""
	for _, file := range files {
		mime := file.MimeType()
		if mime == "" {
			return shareMimeAny
		}

		switch {
		case common == "" || common == mime:
			common = mime
		case shareMimeGroup(common) == shareMimeGroup(mime):
			common = shareMimeGroup(mime) + "/*"
		default:
			return shareMimeAny
		}
	}

	if common == "" {
		return shareMimeAny
	}
	return common
}

// shareMimeGroup returns the first part of a mime type, such as "image" for "image/png".
func shareMimeGroup(mime string) string {
	group, _, _ := strings.Cut(mime, "/")
	return group
}

// ShareFilePaths returns a path on the local file system for each of the files.
// Files that are not local, or all of them if copyAll is set, are copied to a folder named
// [ShareFolderName] in the temporary directory. With copyAll the returned paths are relative
// to that folder. Copies from earlier shares are removed once they are a day old.
func ShareFilePaths(files []fyne.URI, copyAll bool) ([]string, error) {
	root := filepath.Join(os.TempDir(), ShareFolderName)
	dir := ""

	paths := make([]string, 0, len(files))
	for _, file := range files {
		if !copyAll && file.Scheme() == fyne.URISchemeFile {
			paths = append(paths, filepath.FromSlash(file.Path()))
			continue
		}

		if dir == "" {
			if err := os.MkdirAll(root, shareFolderMode); err != nil {
				return nil, err
			}
			cleanShareFiles(root)

			var err error
			dir, err = os.MkdirTemp(root, "")
			if err != nil {
				return nil, err
			}
		}

		// each file has a folder of its own so that duplicate names do not collide
		sub, err := os.MkdirTemp(dir, "")
		if err != nil {
			return nil, err
		}
		path := filepath.Join(sub, ShareFileName(file))
		if err = copyShareFile(file, path); err != nil {
			return nil, err
		}

		if copyAll {
			if path, err = filepath.Rel(root, path); err != nil {
				return nil, err
			}
		}
		paths = append(paths, path)
	}
	return paths, nil
}

func cleanShareFiles(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}

	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || time.Since(info.ModTime()) < shareFileLife {
			continue
		}
		_ = os.RemoveAll(filepath.Join(root, entry.Name()))
	}
}

func copyShareFile(file fyne.URI, path string) error {
	in, err := storage.Reader(file)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, shareFileMode) //gosec:disable G304 -- the path is inside a folder that we created
	if err != nil {
		return err
	}

	if _, err = io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
