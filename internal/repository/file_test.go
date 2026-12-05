package repository

import (
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/storage/repository"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func checkExistance(p string) bool {
	_, err := os.Stat(p)
	if err == nil {
		return true
	}
	if os.IsNotExist(err) {
		return false
	}
	return false
}

func TestFileRepositoryRegistration(t *testing.T) {
	f := NewFileRepository()
	repository.Register("file", f)

	// this should never fail, and we assume it doesn't in other tests here
	// for brevity
	foo, err := storage.ParseURI("file:///foo")
	assert.Nil(t, err)

	// make sure we get the same repo back
	repo, err := repository.ForURI(foo)
	assert.Nil(t, err)
	assert.Equal(t, f, repo)
}

func TestFileRepositoryExists(t *testing.T) {
	dir := t.TempDir()

	existsPath := path.Join(dir, "exists")
	notExistsPath := path.Join(dir, "notExists")

	err := os.WriteFile(existsPath, []byte{1, 2, 3, 4}, 0o755)
	if err != nil {
		t.Fatal(err)
	}

	ex, err := storage.Exists(storage.NewFileURI(existsPath))
	assert.Nil(t, err)
	assert.True(t, ex)

	ex, err = storage.Exists(storage.NewFileURI(notExistsPath))
	assert.Nil(t, err)
	assert.False(t, ex)
}

func TestFileRepositoryReader(t *testing.T) {
	dir := t.TempDir()

	// Create some files to test with.
	fooPath := path.Join(dir, "foo")
	barPath := path.Join(dir, "bar")
	bazPath := path.Join(dir, "baz")
	err := os.WriteFile(fooPath, []byte{}, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(barPath, []byte{1, 2, 3}, 0o755)
	if err != nil {
		t.Fatal(err)
	}

	// Set up our repository - it's OK if we already registered it...
	f := NewFileRepository()
	repository.Register("file", f)

	// ...and some URIs - we know that they will not fail parsing
	foo := storage.NewFileURI(fooPath)
	bar := storage.NewFileURI(barPath)
	baz := storage.NewFileURI(bazPath)

	// Make sure we can read the empty file.
	fooReader, err := storage.Reader(foo)
	assert.Nil(t, err)
	fooData, err := io.ReadAll(fooReader)
	assert.Equal(t, []byte{}, fooData)
	assert.Nil(t, err)
	fooReader.Close()

	// Make sure we can read the file with data.
	barReader, err := storage.Reader(bar)
	assert.Nil(t, err)
	barData, err := io.ReadAll(barReader)
	assert.Equal(t, []byte{1, 2, 3}, barData)
	assert.Nil(t, err)
	barReader.Close()

	// Make sure we get an error if the file doesn't exist.
	bazReader, err := storage.Reader(baz)
	assert.NotNil(t, err)
	bazReader.Close()

	// Also test that CanRead returns the expected results.
	fooCanRead, err := storage.CanRead(foo)
	assert.True(t, fooCanRead)
	assert.Nil(t, err)

	barCanRead, err := storage.CanRead(bar)
	assert.True(t, barCanRead)
	assert.Nil(t, err)

	bazCanRead, err := storage.CanRead(baz)
	assert.False(t, bazCanRead)
	assert.Nil(t, err)
}

func TestFileRepositoryReadSeeker(t *testing.T) {
	dir := t.TempDir()
	fooPath := path.Join(dir, "foo")
	err := os.WriteFile(fooPath, []byte("0123456789"), 0o755)
	if err != nil {
		t.Fatal(err)
	}

	f := NewFileRepository()
	repository.Register("file", f)

	foo := storage.NewFileURI(fooPath)
	r, err := storage.ReadSeeker(foo)
	require.NoError(t, err)
	defer r.Close()
	assert.Equal(t, foo, r.URI())

	buf := make([]byte, 3)
	pos, err := r.Seek(4, io.SeekStart)
	assert.NoError(t, err)
	assert.Equal(t, int64(4), pos)
	_, err = io.ReadFull(r, buf)
	assert.NoError(t, err)
	assert.Equal(t, "456", string(buf))

	pos, err = r.Seek(-2, io.SeekCurrent)
	assert.NoError(t, err)
	assert.Equal(t, int64(5), pos)
	_, err = io.ReadFull(r, buf)
	assert.NoError(t, err)
	assert.Equal(t, "567", string(buf))

	pos, err = r.Seek(-3, io.SeekEnd)
	assert.NoError(t, err)
	assert.Equal(t, int64(7), pos)
	rest, err := io.ReadAll(r)
	assert.NoError(t, err)
	assert.Equal(t, "789", string(rest))

	missing, err := storage.ReadSeeker(storage.NewFileURI(path.Join(dir, "missing")))
	assert.ErrorIs(t, err, os.ErrNotExist)
	assert.True(t, missing == nil, "expected a nil interface, got %#v", missing)

	folder, err := storage.ReadSeeker(storage.NewFileURI(dir))
	assert.Error(t, err)
	assert.NotErrorIs(t, err, repository.ErrOperationNotSupported)
	assert.True(t, folder == nil, "expected a nil interface, got %#v", folder)
}

type modeInfo fs.FileMode

func (modeInfo) Name() string        { return "test" }
func (modeInfo) Size() int64         { return 0 }
func (m modeInfo) Mode() fs.FileMode { return fs.FileMode(m) }
func (modeInfo) ModTime() time.Time  { return time.Time{} }
func (m modeInfo) IsDir() bool       { return fs.FileMode(m).IsDir() }
func (modeInfo) Sys() any            { return nil }

func TestCheckFileType(t *testing.T) {
	assert.NoError(t, checkFileType("test", modeInfo(0)))
	// Windows reports cloud files, such as OneDrive files on demand, as irregular
	assert.NoError(t, checkFileType("test", modeInfo(fs.ModeIrregular)))

	for _, mode := range []fs.FileMode{fs.ModeNamedPipe, fs.ModeSocket, fs.ModeDevice, fs.ModeDevice | fs.ModeCharDevice} {
		assert.ErrorIs(t, checkFileType("test", modeInfo(mode)), repository.ErrOperationNotSupported, mode.String())
	}

	err := checkFileType("test", modeInfo(fs.ModeDir))
	assert.ErrorIs(t, err, syscall.EISDIR)
	assert.NotErrorIs(t, err, repository.ErrOperationNotSupported)
}

func TestSeekError(t *testing.T) {
	notSeekable := &os.PathError{Op: "seek", Path: "foo", Err: syscall.ESPIPE}
	assert.ErrorIs(t, seekError(notSeekable), repository.ErrOperationNotSupported)

	failed := &os.PathError{Op: "seek", Path: "foo", Err: syscall.EIO}
	assert.Equal(t, failed, seekError(failed))
}

func TestFileRepositoryWriter(t *testing.T) {
	dir := t.TempDir()

	// Create some files to test with.
	fooPath := path.Join(dir, "foo")
	barPath := path.Join(dir, "bar")
	bazPath := path.Join(dir, "baz")
	spamHamPath := path.Join(dir, "spam", "ham")
	err := os.WriteFile(fooPath, []byte{}, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(barPath, []byte{1, 2, 3}, 0o755)
	if err != nil {
		t.Fatal(err)
	}

	// Set up our repository - it's OK if we already registered it...
	f := NewFileRepository()
	repository.Register("file", f)

	// ...and some URIs - we know that they will not fail parsing
	foo := storage.NewFileURI(fooPath)
	bar := storage.NewFileURI(barPath)
	baz := storage.NewFileURI(bazPath)
	spamHam := storage.NewFileURI(spamHamPath)

	// Make sure that spamHam errors, since writing to a non-existent
	// parent directory should be an error.
	spamHamWriter, err := storage.Writer(spamHam)
	assert.NotNil(t, err)
	if err == nil {
		// Keep this from bodging up the Windows tests if this is
		// created in error, and then we try to delete it while there
		// is an open handle.
		spamHamWriter.Close()
	}

	// write some data and assert there are no errors
	fooWriter, err := storage.Writer(foo)
	assert.Nil(t, err)
	assert.NotNil(t, fooWriter)

	barWriter, err := storage.Writer(bar)
	assert.Nil(t, err)
	assert.NotNil(t, barWriter)

	bazWriter, err := storage.Writer(baz)
	assert.Nil(t, err)
	assert.NotNil(t, bazWriter)

	n, err := fooWriter.Write([]byte{1, 2, 3, 4, 5})
	assert.Nil(t, err)
	assert.Equal(t, 5, n)

	n, err = barWriter.Write([]byte{6, 7, 8, 9})
	assert.Nil(t, err)
	assert.Equal(t, 4, n)

	n, err = bazWriter.Write([]byte{5, 4, 3, 2, 1, 0})
	assert.Nil(t, err)
	assert.Equal(t, 6, n)

	fooWriter.Close()
	barWriter.Close()
	bazWriter.Close()

	bazAppender, err := storage.Appender(baz)
	assert.Nil(t, err)
	n, err = bazAppender.Write([]byte{1, 2, 3, 4, 5})
	assert.Nil(t, err)
	assert.Equal(t, 5, n)

	bazAppender.Close()

	// now make sure we can read the data back correctly
	fooReader, err := storage.Reader(foo)
	assert.Nil(t, err)
	fooData, err := io.ReadAll(fooReader)
	assert.Equal(t, []byte{1, 2, 3, 4, 5}, fooData)
	assert.Nil(t, err)

	barReader, err := storage.Reader(bar)
	assert.Nil(t, err)
	barData, err := io.ReadAll(barReader)
	assert.Equal(t, []byte{6, 7, 8, 9}, barData)
	assert.Nil(t, err)

	bazReader, err := storage.Reader(baz)
	assert.Nil(t, err)
	bazData, err := io.ReadAll(bazReader)
	assert.Equal(t, []byte{5, 4, 3, 2, 1, 0, 1, 2, 3, 4, 5}, bazData)
	assert.Nil(t, err)

	// close the readers, since Windows won't let us delete things with
	// open handles to them
	fooReader.Close()
	barReader.Close()
	bazReader.Close()

	// now let's test deletion
	err = storage.Delete(foo)
	assert.Nil(t, err)

	err = storage.Delete(bar)
	assert.Nil(t, err)

	err = storage.Delete(baz)
	assert.Nil(t, err)

	fooExists, err := storage.Exists(foo)
	assert.False(t, fooExists)
	assert.Nil(t, err)

	barExists, err := storage.Exists(bar)
	assert.False(t, barExists)
	assert.Nil(t, err)

	bazExists, err := storage.Exists(baz)
	assert.False(t, bazExists)
	assert.Nil(t, err)
}

func TestFileRepositoryCanWrite(t *testing.T) {
	dir := t.TempDir()

	// Create some files to test with.
	fooPath := path.Join(dir, "foo")
	barPath := path.Join(dir, "bar")
	bazPath := path.Join(dir, "baz")
	err := os.WriteFile(fooPath, []byte{}, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(barPath, []byte{1, 2, 3}, 0o755)
	if err != nil {
		t.Fatal(err)
	}

	// Set up our repository - it's OK if we already registered it...
	f := NewFileRepository()
	repository.Register("file", f)

	// ...and some URIs - we know that they will not fail parsing
	foo := storage.NewFileURI(fooPath)
	bar := storage.NewFileURI(barPath)
	baz := storage.NewFileURI(bazPath)

	fooCanWrite, err := storage.CanWrite(foo)
	assert.True(t, fooCanWrite)
	assert.Nil(t, err)

	barCanWrite, err := storage.CanWrite(bar)
	assert.True(t, barCanWrite)
	assert.Nil(t, err)

	bazCanWrite, err := storage.CanWrite(baz)
	assert.True(t, bazCanWrite)
	assert.Nil(t, err)
}

func TestFileRepositoryParent(t *testing.T) {
	// Set up our repository - it's OK if we already registered it.
	f := NewFileRepository()
	repository.Register("file", f)

	// note the trailing slashes are significant, as they tend to belie a
	// directory

	parent, err := storage.Parent(storage.NewFileURI("/foo/bar/baz"))
	assert.Nil(t, err)
	assert.Equal(t, "file:///foo/bar/", parent.String())

	parent, err = storage.Parent(storage.NewFileURI("/foo/bar/baz/"))
	assert.Nil(t, err)
	assert.Equal(t, "file:///foo/bar/", parent.String())

	if runtime.GOOS == "windows" {
		parent, err = storage.Parent(storage.NewFileURI("C:/foo/bar/baz/"))
		assert.Nil(t, err)
		assert.Equal(t, "file://C:/foo/bar/", parent.String())

		// Only the Windows version of filepath will know how to handle
		// backslashes.
		uri := storage.NewFileURI("C:\\foo\\bar\\baz\\")
		assert.Equal(t, "file://C:/foo/bar/baz/", uri.String())
		uri = storage.NewFileURI("C:\\foo\\bar\\baz\\")
		assert.Equal(t, "file://C:/foo/bar/baz/", uri.String())

		parent, err = storage.Parent(uri)
		assert.Nil(t, err)
		assert.Equal(t, "file://C:/foo/bar/", parent.String())
	}

	_, err = storage.Parent(storage.NewFileURI("/"))
	assert.Equal(t, repository.ErrURIRoot, err)

	// Test with URI returning empty path (as storage.NewFileURI("") returns PWD):
	_, err = storage.Parent(repository.NewFileURI(""))
	assert.Equal(t, repository.ErrURIRoot, err)

	if runtime.GOOS == "windows" {
		// This is only an error under Windows, on *NIX this is a
		// relative path to a directory named "C:", which is completely
		// valid.

		// This should cause an error, since this is a Windows-style
		// path and thus we can't get the parent of a drive letter.
		_, err = storage.Parent(storage.NewFileURI("C:/"))
		assert.Equal(t, repository.ErrURIRoot, err)

		parent, err = storage.Parent(storage.NewFileURI("C:/foo"))
		assert.NoError(t, err)
		assert.Equal(t, "file://C:/", parent.String())

		// Windows supports UNIX-style paths. /C:/ is also a valid path.
		parent, err = storage.Parent(storage.NewFileURI("/C:/"))
		assert.NoError(t, err)
		assert.Equal(t, "file:///", parent.String())
	} else {
		u := storage.NewFileURI("/:")
		parent, err = storage.Parent(u)
		assert.NoError(t, err)
		assert.Equal(t, "file:///", parent.String())
	}
}

func TestFileRepositoryChild(t *testing.T) {
	// Set up our repository - it's OK if we already registered it.
	f := NewFileRepository()
	repository.Register("file", f)

	p, _ := storage.Child(storage.NewFileURI("/foo/bar"), "baz")
	assert.Equal(t, "file:///foo/bar/baz", p.String())

	p, _ = storage.Child(storage.NewFileURI("/foo/bar/"), "baz")
	assert.Equal(t, "file:///foo/bar/baz", p.String())

	if runtime.GOOS == "windows" {
		// Only the Windows version of filepath will know how to handle
		// backslashes.
		uri := storage.NewFileURI("C:\\foo\\bar\\")
		assert.Equal(t, "file://C:/foo/bar/", uri.String())

		p, _ = storage.Child(uri, "baz")
		assert.Equal(t, "file://C:/foo/bar/baz", p.String())
	}
}

func TestFileRepositoryCopy(t *testing.T) {
	dir := t.TempDir()

	// Create some files to test with.
	fooPath := path.Join(dir, "foo")
	barPath := path.Join(dir, "bar")
	err := os.WriteFile(fooPath, []byte{1, 2, 3, 4, 5}, 0o755)
	if err != nil {
		t.Fatal(err)
	}

	foo := storage.NewFileURI(fooPath)
	bar := storage.NewFileURI(barPath)

	err = storage.Copy(foo, bar)
	assert.Nil(t, err)

	fooData, err := os.ReadFile(fooPath)
	assert.Nil(t, err)

	barData, err := os.ReadFile(barPath)
	assert.Nil(t, err)

	assert.Equal(t, fooData, barData)
}

func TestFileRepositoryCopyDirectory(t *testing.T) {
	dir := t.TempDir()

	// Create a file in a dir to test with
	parentPath := path.Join(dir, "parentDir")
	fooPath := path.Join(parentPath, "foo")
	childDirPath := path.Join(parentPath, "childDir")

	newParentPath := path.Join(dir, "newParentDir")
	newFooPath := path.Join(newParentPath, "foo")
	newChildDirPath := path.Join(newParentPath, "childDir")

	_ = os.Mkdir(parentPath, 0o755)
	_ = os.Mkdir(childDirPath, 0o755)
	err := os.WriteFile(fooPath, []byte{1, 2, 3, 4, 5}, 0o755)
	if err != nil {
		t.Fatal(err)
	}

	parent := storage.NewFileURI(parentPath)
	foo := storage.NewFileURI(fooPath)
	newParent := storage.NewFileURI(newParentPath)
	newChildDir := storage.NewFileURI(newChildDirPath)

	err = storage.Copy(parent, newParent)
	assert.Nil(t, err)

	newData, err := os.ReadFile(newFooPath)
	assert.Nil(t, err)

	assert.Equal(t, []byte{1, 2, 3, 4, 5}, newData)

	// Make sure that the source still exists.
	ex, err := storage.Exists(foo)
	assert.Nil(t, err)
	assert.True(t, ex)

	// Make sure that the destination exists.
	ex, err = storage.Exists(newParent)
	assert.Nil(t, err)
	assert.True(t, ex)

	// Make sure that the child directory exists.
	ex, err = storage.Exists(newChildDir)
	assert.Nil(t, err)
	assert.True(t, ex)
}

func TestFileRepositoryMove(t *testing.T) {
	dir := t.TempDir()

	// Create some files to test with.
	fooPath := path.Join(dir, "foo")
	barPath := path.Join(dir, "bar")
	err := os.WriteFile(fooPath, []byte{1, 2, 3, 4, 5}, 0o755)
	if err != nil {
		t.Fatal(err)
	}

	foo := storage.NewFileURI(fooPath)
	bar := storage.NewFileURI(barPath)

	err = storage.Move(foo, bar)
	assert.Nil(t, err)

	barData, err := os.ReadFile(barPath)
	assert.Nil(t, err)

	assert.Equal(t, []byte{1, 2, 3, 4, 5}, barData)

	// Make sure that the source doesn't exist anymore.
	ex, err := storage.Exists(foo)
	assert.Nil(t, err)
	assert.False(t, ex)
}

func TestFileRepositoryMoveDirectory(t *testing.T) {
	dir := t.TempDir()

	// Create a file in a dir to test with
	parentPath := path.Join(dir, "parent")
	fooPath := path.Join(parentPath, "foo")
	newParentPath := path.Join(dir, "newParent")
	newFooPath := path.Join(newParentPath, "foo")

	_ = os.Mkdir(parentPath, 0o755)
	err := os.WriteFile(fooPath, []byte{1, 2, 3, 4, 5}, 0o755)
	if err != nil {
		t.Fatal(err)
	}

	parent := storage.NewFileURI(parentPath)
	foo := storage.NewFileURI(fooPath)
	newParent := storage.NewFileURI(newParentPath)

	err = storage.Move(parent, newParent)
	assert.Nil(t, err)

	newData, err := os.ReadFile(newFooPath)
	assert.Nil(t, err)

	assert.Equal(t, []byte{1, 2, 3, 4, 5}, newData)

	// Make sure that the source doesn't exist anymore.
	ex, err := storage.Exists(foo)
	assert.Nil(t, err)
	assert.False(t, ex)
}

func TestFileRepositoryListing(t *testing.T) {
	dir := t.TempDir()

	// Create some files to tests with.
	fooPath := path.Join(dir, "foo")
	os.Mkdir(fooPath, 0o755)
	os.Mkdir(path.Join(fooPath, "bar"), 0o755)
	os.Mkdir(path.Join(fooPath, "baz"), 0o755)
	os.Mkdir(path.Join(fooPath, "baz", "quux"), 0o755)

	foo := storage.NewFileURI(fooPath)

	canList, err := storage.CanList(foo)
	assert.Nil(t, err)
	assert.True(t, canList)

	// also check the empty dir
	childDir := storage.NewFileURI(path.Join(fooPath, "baz", "quux"))
	canList, err = storage.CanList(childDir)
	assert.Nil(t, err)
	assert.True(t, canList)

	listing, err := storage.List(foo)
	assert.Nil(t, err)
	assert.Equal(t, 2, len(listing))
	stringListing := []string{}
	for _, u := range listing {
		stringListing = append(stringListing, u.String())
	}
	assert.ElementsMatch(t, []string{"file://" + filepath.ToSlash(path.Join(dir, "foo", "bar")), "file://" + filepath.ToSlash(path.Join(dir, "foo", "baz"))}, stringListing)
}

func TestFileRepositoryCreateListable(t *testing.T) {
	dir := t.TempDir()

	f := NewFileRepository()
	repository.Register("file", f)

	fooPath := path.Join(dir, "foo")
	fooBarPath := path.Join(dir, "foo", "bar")
	foo := storage.NewFileURI(fooPath)
	fooBar := storage.NewFileURI(fooBarPath)

	// Creating a dir with no parent should fail
	err := storage.CreateListable(fooBar)
	assert.NotNil(t, err)

	// Creating foo should work though
	err = storage.CreateListable(foo)
	assert.Nil(t, err)

	// and now we should be able to create fooBar
	err = storage.CreateListable(fooBar)
	assert.Nil(t, err)

	// make sure the OS thinks these dirs really exist
	assert.True(t, checkExistance(fooPath))
	assert.True(t, checkExistance(fooBarPath))
}

func TestFileRepositoryDeleteAll(t *testing.T) {
	dir := t.TempDir()

	f := NewFileRepository()
	repository.Register("file", f)

	fooPath := path.Join(dir, "foo")
	fooBarPath := path.Join(dir, "foo", "bar")
	foo := storage.NewFileURI(fooPath)
	fooBarAPath := path.Join(dir, "foo", "bar", "a")

	err := os.MkdirAll(fooBarPath, 0o755)
	assert.Nil(t, err)
	file, err := os.Create(fooBarAPath)
	assert.Nil(t, err)
	file.Close()

	err = storage.DeleteAll(foo)
	assert.Nil(t, err)

	assert.False(t, checkExistance(fooPath))
	assert.False(t, checkExistance(fooBarPath))
	assert.False(t, checkExistance(fooBarAPath))
}
