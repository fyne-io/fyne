package dialog

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"fyne.io/fyne/v2/storage"
)

func TestDefaultSaveName(t *testing.T) {
	tests := map[string]struct {
		filter storage.FileFilter
		want   string
	}{
		"no filter": {
			filter: nil,
			want:   "Untitled",
		},
		"extension": {
			filter: storage.NewExtensionFileFilter([]string{".txt"}),
			want:   "Untitled.txt",
		},
		"first of several extensions": {
			filter: storage.NewExtensionFileFilter([]string{".png", ".jpg"}),
			want:   "Untitled.png",
		},
		"no extensions": {
			filter: storage.NewExtensionFileFilter(nil),
			want:   "Untitled",
		},
		"mime type": {
			filter: storage.NewMimeTypeFileFilter([]string{"image/png"}),
			want:   "Untitled.png",
		},
		"mime type with a preferred extension": {
			filter: storage.NewMimeTypeFileFilter([]string{"image/jpeg"}),
			want:   "Untitled.jpg",
		},
		"plain text": {
			filter: storage.NewMimeTypeFileFilter([]string{"text/plain"}),
			want:   "Untitled.txt",
		},
		"html": {
			filter: storage.NewMimeTypeFileFilter([]string{"text/html"}),
			want:   "Untitled.html",
		},
		"wildcard mime type": {
			filter: storage.NewMimeTypeFileFilter([]string{"image/*"}),
			want:   "Untitled",
		},
		"wildcard then a mime type": {
			filter: storage.NewMimeTypeFileFilter([]string{"image/*", "image/png"}),
			want:   "Untitled.png",
		},
		"unknown mime type": {
			filter: storage.NewMimeTypeFileFilter([]string{"application/x-fyne-no-such-type"}),
			want:   "Untitled",
		},
		"no mime types": {
			filter: storage.NewMimeTypeFileFilter(nil),
			want:   "Untitled",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tt.want, defaultSaveName(tt.filter))
		})
	}
}
