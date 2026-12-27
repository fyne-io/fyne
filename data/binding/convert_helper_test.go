package binding

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"fyne.io/fyne/v2/storage"
)

func TestStripPrecision(t *testing.T) {
	format := "%2.3f"
	assert.Equal(t, "%2f", stripFormatPrecision(format))
	format = "total=%3.4f%%"
	assert.Equal(t, "total=%3f%%", stripFormatPrecision(format))

	format = "%.2f"
	assert.Equal(t, "%f", stripFormatPrecision(format))

	format = "%4d"
	assert.Equal(t, "%4d", stripFormatPrecision(format))

	format = "%v"
	assert.Equal(t, "%v", stripFormatPrecision(format))

	format = "%.f"
	assert.Equal(t, "%f", stripFormatPrecision(format))

	format = "foo=%.f"
	assert.Equal(t, "foo=%f", stripFormatPrecision(format))

	format = "% .2f m"
	assert.Equal(t, "%f m", stripFormatPrecision(format))
	format = "flag=%t"
	assert.Equal(t, "flag=%t", stripFormatPrecision(format))

	format = "%d files"
	assert.Equal(t, "%d files", stripFormatPrecision(format))

	format = "%s: %.2f"
	assert.Equal(t, "%s: %f", stripFormatPrecision(format))
}

func TestURIFromStringHelper(t *testing.T) {
	str := "file:///tmp/test.txt"
	u, err := parseURI(str)

	assert.Nil(t, err)
	assert.Equal(t, str, u.String())
}

func Test_formatURI(t *testing.T) {
	u := storage.NewFileURI("/tmp/test.txt")
	str, err := formatURI(u)

	assert.Nil(t, err)
	assert.Equal(t, u.String(), str)

	str, err = formatURI(nil)
	assert.Nil(t, err)
	assert.Equal(t, "", str)
}
