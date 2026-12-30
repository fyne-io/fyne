package driver

import "fyne.io/fyne/v2"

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
