//go:build !ios && !android

package mobile

import (
	"io"
	"os"

	"fyne.io/fyne/v2"
	intRepo "fyne.io/fyne/v2/internal/repository"
	"fyne.io/fyne/v2/storage/repository"
)

func deleteURI(_ fyne.URI) error {
	// no-op as we use the internal FileRepository
	return nil
}

func existsURI(fyne.URI) (bool, error) {
	// no-op as we use the internal FileRepository
	return false, nil
}

func nativeFileOpen(*fileOpen) (io.ReadCloser, error) {
	// no-op as we use the internal FileRepository
	return nil, nil
}

func nativeFileOpenSeekable(fyne.URI) (*os.File, func() error, error) {
	// not used as we use the internal FileRepository
	return nil, nil, repository.ErrOperationNotSupported
}

func nativeFileSave(*fileSave, bool) (io.WriteCloser, error) {
	// no-op as we use the internal FileRepository
	return nil, nil
}

func registerRepository(_ *driver) {
	repository.Register(fyne.URISchemeFile, intRepo.NewFileRepository())
}
