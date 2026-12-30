//go:build wasm

package glfw

import (
	"errors"
	"syscall/js"

	"fyne.io/fyne/v2"
	intdriver "fyne.io/fyne/v2/internal/driver"
)

var _ intdriver.NativeSharer = (*window)(nil)

// ShowNativeShare presents the share interface of the browser, if it provides one.
// The browser decides where this appears so the anchor is not used.
func (w *window) ShowNativeShare(content fyne.ShareContent, _ fyne.Position, _ fyne.Size) (shown bool) {
	navigator := js.Global().Get("navigator")
	if !navigator.Truthy() || navigator.Get("share").Type() != js.TypeFunction {
		return false
	}

	data := js.Global().Get("Object").New()
	if content.Title != "" {
		data.Set("title", content.Title)
	}
	if content.Text != "" {
		data.Set("text", content.Text)
	}
	if content.URL != nil {
		data.Set("url", content.URL.String())
	}

	defer func() {
		if recover() != nil { // a browser that rejects the request before returning a promise
			shown = false
		}
	}()
	if navigator.Get("canShare").Type() == js.TypeFunction && !navigator.Call("canShare", data).Bool() {
		return false
	}

	var done, failed js.Func
	release := func() {
		done.Release()
		failed.Release()
	}
	done = js.FuncOf(func(js.Value, []js.Value) any {
		release()
		return nil
	})
	failed = js.FuncOf(func(_ js.Value, args []js.Value) any {
		release()
		// AbortError is reported when the user dismisses the share options
		if len(args) > 0 && args[0].Truthy() && args[0].Get("name").String() != "AbortError" {
			fyne.LogError("Unable to share", errors.New(args[0].Get("message").String()))
		}
		return nil
	})
	navigator.Call("share", data).Call("then", done, failed)
	return true
}
