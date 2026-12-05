//go:build !ios && !android

package mobile

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/storage/repository"
)

func TestFileRepositoryReadSeeker(t *testing.T) {
	// on desktop builds the mobile driver uses the internal FileRepository instead
	r, err := (&mobileFileRepo{}).ReadSeeker(storage.NewFileURI("/foo"))
	assert.ErrorIs(t, err, repository.ErrOperationNotSupported)
	assert.True(t, r == nil, "expected a nil interface, got %#v", r)
}
