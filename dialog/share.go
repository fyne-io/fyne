package dialog

import (
	"errors"
	"net/url"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	intdriver "fyne.io/fyne/v2/internal/driver"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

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
// The content must have at least one of its Text or URL fields set.
//
// Since: 2.9
func NewShare(content fyne.ShareContent, parent fyne.Window) *ShareDialog {
	return &ShareDialog{content: content, parent: parent}
}

// ShowShare presents the options for sharing the specified content over the parent window.
// The content must have at least one of its Text or URL fields set.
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
	if s.content.Text == "" && s.content.URL == nil {
		fyne.LogError("Unable to share", errors.New("share content must set Text or URL"))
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
	preview := widget.NewLabel(intdriver.ShareText(s.content))
	preview.Truncation = fyne.TextTruncateEllipsis
	items = append(items, preview)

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
	items = append(items, action(lang.L("Send Email"), theme.MailComposeIcon(), func() {
		if err := app.OpenURL(shareMailURL(s.content)); err != nil {
			fyne.LogError("Unable to open email for share", err)
		}
	}))

	d = NewCustom(lang.L("Share"), lang.L("Cancel"), container.NewVBox(items...), s.parent)
	d.Show()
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
