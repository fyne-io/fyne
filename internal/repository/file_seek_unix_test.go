//go:build linux || darwin

package repository

import (
	"os"
	"path"
	"syscall"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/storage/repository"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFileRepositoryReadSeeker_Pipe(t *testing.T) {
	fifoPath := path.Join(t.TempDir(), "fifo")
	require.NoError(t, syscall.Mkfifo(fifoPath, 0o600))
	repository.Register("file", NewFileRepository())

	// opening a named pipe with no writer blocks, so this must not open it
	type result struct {
		r   fyne.URIReadSeekCloser
		err error
	}
	done := make(chan result, 1)
	go func() {
		r, err := storage.ReadSeeker(storage.NewFileURI(fifoPath))
		done <- result{r, err}
	}()

	select {
	case res := <-done:
		assert.ErrorIs(t, res.err, repository.ErrOperationNotSupported)
		assert.True(t, res.r == nil, "expected a nil interface, got %#v", res.r)
	case <-time.After(5 * time.Second):
		t.Fatal("ReadSeeker blocked opening a named pipe")
	}
}

func TestOpenSeekable_Device(t *testing.T) {
	// devices can report successful seeks without being files
	f, err := OpenSeekable("/dev/null")
	assert.ErrorIs(t, err, repository.ErrOperationNotSupported)
	assert.Nil(t, f)
}

func TestCheckSeekable_Pipe(t *testing.T) {
	r, w, err := os.Pipe()
	require.NoError(t, err)
	defer r.Close()
	defer w.Close()

	assert.ErrorIs(t, CheckSeekable(r), repository.ErrOperationNotSupported)
}
