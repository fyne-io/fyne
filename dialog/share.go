package dialog

import (
	"errors"
	"io"
	"net/url"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	intdriver "fyne.io/fyne/v2/internal/driver"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// shareDialogWidth is the width that our own share dialog will be, if the window is large enough.
const shareDialogWidth = 280

// ShareDialog presents the options for sharing content with other apps.
// Where the operating system provides a share interface it will be used,
// otherwise a dialog is shown offering the actions available on this system.
//
// Since: 2.9
type ShareDialog struct {
	content fyne.ShareContent
	parent  fyne.Window
	anchor  fyne.CanvasObject
}

// NewShare creates a share dialog for the specified content, to be presented over the parent window.
// The content must have at least one of its Text, URL or Files fields set.
//
// Since: 2.9
func NewShare(content fyne.ShareContent, parent fyne.Window) *ShareDialog {
	return &ShareDialog{content: content, parent: parent}
}

// ShowShare presents the options for sharing the specified content over the parent window.
// The content must have at least one of its Text, URL or Files fields set.
//
// Since: 2.9
func ShowShare(content fyne.ShareContent, parent fyne.Window) {
	NewShare(content, parent).Show()
}

// SetAnchor sets the object that the share relates to, typically the button that was tapped.
// Systems that attach their share interface to an element, such as iPadOS and macOS, will
// position it next to this object. If no anchor is set the centre of the window is used.
func (s *ShareDialog) SetAnchor(o fyne.CanvasObject) {
	s.anchor = o
}

// Show presents the share options to the user.
func (s *ShareDialog) Show() {
	if !intdriver.ShareHasContent(s.content) {
		fyne.LogError("Unable to share", errors.New("share content must set Text, URL or Files"))
		return
	}

	if native, ok := s.parent.(intdriver.NativeSharer); ok {
		pos, size := s.anchorArea()
		if native.ShowNativeShare(s.content, pos, size) {
			return
		}
	}

	s.showFallback()
}

func (s *ShareDialog) anchorArea() (fyne.Position, fyne.Size) {
	if s.anchor != nil {
		pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(s.anchor)
		return pos, s.anchor.Size()
	}

	size := s.parent.Canvas().Size()
	return fyne.NewPos(size.Width/2, size.Height/2), fyne.Size{}
}

// showFallback presents a dialog of the share actions that we can offer directly,
// for systems that do not provide a share interface.
func (s *ShareDialog) showFallback() {
	var d *CustomDialog
	action := func(label string, icon fyne.Resource, run func()) fyne.CanvasObject {
		return &widget.Button{Text: label, Icon: icon, Alignment: widget.ButtonAlignLeading, OnTapped: func() {
			d.Hide()
			run()
		}}
	}

	app := fyne.CurrentApp()
	var items []fyne.CanvasObject
	if s.content.Title != "" {
		title := widget.NewLabelWithStyle(s.content.Title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
		title.Truncation = fyne.TextTruncateEllipsis
		items = append(items, title)
	}
	if text := intdriver.ShareText(s.content); text != "" {
		preview := widget.NewLabel(text)
		preview.Truncation = fyne.TextTruncateEllipsis
		items = append(items, preview)
	}
	if len(s.content.Files) > 0 {
		names := make([]string, len(s.content.Files))
		for i, file := range s.content.Files {
			names[i] = intdriver.ShareFileName(file)
		}
		files := widget.NewLabel(strings.Join(names, ", "))
		files.Truncation = fyne.TextTruncateEllipsis
		items = append(items, files)
	}

	run := func(f func() error) func() {
		return func() {
			if err := f(); err != nil {
				ShowError(err, s.parent)
			}
		}
	}
	if s.content.Text != "" {
		items = append(items, action(lang.L("Copy Text"), theme.ContentCopyIcon(), func() {
			app.Clipboard().SetContent(s.content.Text)
		}))
	}
	if s.content.URL != nil {
		items = append(items, action(lang.L("Copy Link"), theme.ContentCopyIcon(), func() {
			app.Clipboard().SetContent(s.content.URL.String())
		}))
	}
	if email := s.emailAction(); email != nil {
		items = append(items, action(lang.L("Send Email"), theme.MailComposeIcon(), run(email)))
	}
	if len(s.content.Files) > 0 {
		if open := shareOpenWith(s.content); open != nil {
			items = append(items, action(lang.L("Open With"), theme.FileApplicationIcon(), run(open)))
		}

		if len(s.content.Files) == 1 {
			items = append(items, action(lang.L("Save As"), theme.DocumentSaveIcon(), s.saveFile))
		} else {
			items = append(items, action(lang.L("Save to Folder"), theme.DocumentSaveIcon(), s.saveFiles))
		}
	}

	d = NewCustom(lang.L("Share"), lang.L("Cancel"), container.NewVBox(items...), s.parent)
	// the preview text is truncated so it asks for no width, allow it some room where the window has space
	width := fyne.Min(shareDialogWidth, s.parent.Canvas().Size().Width-theme.Padding()*4)
	d.Resize(fyne.NewSize(width, 0))
	d.Show()
}

// emailAction returns the function that starts an email for the content,
// or nil if this system has no way to send all of it by email.
func (s *ShareDialog) emailAction() func() error {
	if len(s.content.Files) > 0 {
		return shareEmailFiles(s.content) // a mail link cannot carry attachments
	}

	return func() error {
		return fyne.CurrentApp().OpenURL(shareMailURL(s.content))
	}
}

// saveFile asks where the single shared file should be saved, and writes it there.
func (s *ShareDialog) saveFile() {
	file := s.content.Files[0]
	// open the source first so that no file is created if it cannot be read
	in, err := storage.Reader(file)
	if err != nil {
		ShowError(err, s.parent)
		return
	}

	save := NewFileSave(func(out fyne.URIWriteCloser, err error) {
		if err != nil || out == nil {
			_ = in.Close()
			if err != nil {
				ShowError(err, s.parent)
			}
			return
		}

		if err = writeShareFile(in, out); err != nil {
			ShowError(err, s.parent)
		}
	}, s.parent)
	save.SetFileName(intdriver.ShareFileName(file))
	save.Show()
}

// saveFiles asks for a folder and writes each of the shared files into it.
func (s *ShareDialog) saveFiles() {
	ShowFolderOpen(func(dir fyne.ListableURI, err error) {
		if err != nil {
			ShowError(err, s.parent)
			return
		}
		if dir == nil {
			return
		}

		for _, file := range s.content.Files {
			err = saveShareFile(file, dir)
			if err != nil {
				ShowError(err, s.parent)
				return
			}
		}
	}, s.parent)
}

func saveShareFile(file fyne.URI, dir fyne.ListableURI) error {
	dest, err := storage.Child(dir, intdriver.ShareFileName(file))
	if err != nil {
		return err
	}

	// open the source first so that no file is created if it cannot be read
	in, err := storage.Reader(file)
	if err != nil {
		return err
	}
	out, err := storage.Writer(dest)
	if err != nil {
		_ = in.Close()
		return err
	}

	return writeShareFile(in, out)
}

// writeShareFile copies the content to the writer and closes them both.
// If the copy fails the incomplete file is removed.
func writeShareFile(in io.ReadCloser, out fyne.URIWriteCloser) error {
	_, err := io.Copy(out, in)
	_ = in.Close()
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		_ = storage.Delete(out.URI())
	}
	return err
}

// shareMailURL builds the link that opens a new email containing the content.
func shareMailURL(content fyne.ShareContent) *url.URL {
	escape := func(text string) string {
		// mail apps do not decode "+" as a space, so we use percent encoding throughout
		return strings.ReplaceAll(url.QueryEscape(text), "+", "%20")
	}

	query := "body=" + escape(intdriver.ShareText(content))
	if content.Title != "" {
		query = "subject=" + escape(content.Title) + "&" + query
	}

	return &url.URL{Scheme: "mailto", RawQuery: query}
}
