//go:build wasm

package glfw

import (
	"errors"
	"io"
	"syscall/js"

	"fyne.io/fyne/v2"
	intdriver "fyne.io/fyne/v2/internal/driver"
	"fyne.io/fyne/v2/storage"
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

	if len(content.Files) > 0 {
		files, err := shareJSFiles(content.Files)
		if err != nil {
			fyne.LogError("Unable to prepare files to share", err)
			return false
		}
		data.Set("files", files)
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

// shareJSFiles loads the content of each file into a browser File object.
func shareJSFiles(files []fyne.URI) (js.Value, error) {
	list := js.Global().Get("Array").New()
	for _, file := range files {
		in, err := storage.Reader(file)
		if err != nil {
			return js.Undefined(), err
		}
		content, err := io.ReadAll(in)
		_ = in.Close()
		if err != nil {
			return js.Undefined(), err
		}

		bytes := js.Global().Get("Uint8Array").New(len(content))
		js.CopyBytesToJS(bytes, content)
		parts := js.Global().Get("Array").New()
		parts.Call("push", bytes)

		options := js.Global().Get("Object").New()
		if mime := file.MimeType(); mime != "" {
			options.Set("type", mime)
		}
		list.Call("push", js.Global().Get("File").New(parts, intdriver.ShareFileName(file), options))
	}
	return list, nil
}
