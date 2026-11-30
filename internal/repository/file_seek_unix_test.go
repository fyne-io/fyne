//go:build linux || darwin

package repository

import (
	"os"
	"path"
	"syscall"
	"testing"

	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/storage/repository"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFileRepositoryReadSeeker_Pipe(t *testing.T) {
	fifoPath := path.Join(t.TempDir(), "fifo")
	require.NoError(t, syscall.Mkfifo(fifoPath, 0o600))

	// keep a writer open so that opening the read end does not block
	w, err := os.OpenFile(fifoPath, os.O_RDWR, 0)
	require.NoError(t, err)
	defer w.Close()

	repository.Register("file", NewFileRepository())
	r, err := storage.ReadSeeker(storage.NewFileURI(fifoPath))
	assert.ErrorIs(t, err, repository.ErrOperationNotSupported)
	assert.True(t, r == nil, "expected a nil interface, got %#v", r)

	// a regular reader still works, so callers can fall back
	reader, err := storage.Reader(storage.NewFileURI(fifoPath))
	require.NoError(t, err)
	reader.Close()
}

func TestCheckSeekable_Pipe(t *testing.T) {
	r, w, err := os.Pipe()
	require.NoError(t, err)
	defer r.Close()
	defer w.Close()

	assert.ErrorIs(t, CheckSeekable(r), repository.ErrOperationNotSupported)
}
