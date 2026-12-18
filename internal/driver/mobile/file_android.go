//go:build android

package mobile

/*
#cgo LDFLAGS: -landroid -llog

#include <stdlib.h>
#include <stdbool.h>

bool deleteURI(uintptr_t jni_env, uintptr_t ctx, char* uriCstr);
bool existsURI(uintptr_t jni_env, uintptr_t ctx, char* uriCstr);
void* openStream(uintptr_t jni_env, uintptr_t ctx, char* uriCstr);
void* openFileDescriptor(uintptr_t jni_env, uintptr_t ctx, char* uriCstr, int* fd);
void closeFileDescriptor(uintptr_t jni_env, uintptr_t ctx, void* pfd);
char* readStream(uintptr_t jni_env, uintptr_t ctx, void* stream, int len, int* total);
void* saveStream(uintptr_t jni_env, uintptr_t ctx, char* uriCstr, bool truncate);
void writeStream(uintptr_t jni_env, uintptr_t ctx, void* stream, char* data, int len);
void closeStream(uintptr_t jni_env, uintptr_t ctx, void* stream);
*/
import "C"

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"sync"
	"unsafe"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/internal/driver/mobile/app"
	intRepo "fyne.io/fyne/v2/internal/repository"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/storage/repository"
)

type javaStream struct {
	stream unsafe.Pointer // java.io.InputStream
	mu     sync.Mutex
	closed bool
}

// Declare conformity to ReadCloser interface
var _ io.ReadCloser = (*javaStream)(nil)

// errStreamClosed is returned when attempting to use a closed stream
var errStreamClosed = errors.New("stream is closed")

func (s *javaStream) Read(p []byte) (int, error) {
	s.mu.Lock()
	if s.closed || s.stream == nil {
		s.mu.Unlock()
		return 0, errStreamClosed
	}
	stream := s.stream
	s.mu.Unlock()

	count := 0
	err := app.RunOnJVM(func(_, env, ctx uintptr) error {
		cCount := C.int(0)
		cBytes := unsafe.Pointer(C.readStream(C.uintptr_t(env), C.uintptr_t(ctx), stream, C.int(len(p)), &cCount))
		if cCount == -1 || cBytes == nil {
			return io.EOF
		}
		defer C.free(cBytes)
		count = int(cCount)

		bytes := C.GoBytes(cBytes, cCount)
		for i := 0; i < int(count); i++ {
			p[i] = bytes[i]
		}
		return nil
	})

	return int(count), err
}

func (s *javaStream) Close() error {
	s.mu.Lock()
	if s.closed || s.stream == nil {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	stream := s.stream
	s.stream = nil
	s.mu.Unlock()

	app.RunOnJVM(func(_, env, ctx uintptr) error {
		C.closeStream(C.uintptr_t(env), C.uintptr_t(ctx), stream)
		return nil
	})

	return nil
}

func openStream(uri string) unsafe.Pointer {
	uriStr := C.CString(uri)
	defer C.free(unsafe.Pointer(uriStr))

	var stream unsafe.Pointer
	app.RunOnJVM(func(_, env, ctx uintptr) error {
		streamPtr := C.openStream(C.uintptr_t(env), C.uintptr_t(ctx), uriStr)
		if streamPtr == C.NULL {
			return os.ErrNotExist
		}

		stream = unsafe.Pointer(streamPtr)
		return nil
	})
	return stream
}

func nativeFileOpen(f *fileOpen) (io.ReadCloser, error) {
	if f.uri == nil || f.uri.String() == "" {
		return nil, nil
	}

	ret := openStream(f.uri.String())
	if ret == nil {
		return nil, storage.ErrNotExists
	}

	stream := &javaStream{}
	stream.stream = ret
	return stream, nil
}

// fdPermissionDenied matches FD_PERMISSION_DENIED in android.c
const fdPermissionDenied = -2

func nativeFileOpenSeekable(u fyne.URI) (*os.File, func() error, error) {
	if u == nil || u.String() == "" {
		return nil, nil, storage.ErrNotExists
	}
	if u.Scheme() == fyne.URISchemeFile {
		f, err := intRepo.OpenSeekable(u.Path())
		return f, nil, err
	}

	uriStr := C.CString(u.String())
	defer C.free(unsafe.Pointer(uriStr))

	var pfd unsafe.Pointer
	fd := C.int(-1)
	err := app.RunOnJVM(func(_, env, ctx uintptr) error {
		pfd = C.openFileDescriptor(C.uintptr_t(env), C.uintptr_t(ctx), uriStr, &fd)
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	if pfd == nil {
		if fd == fdPermissionDenied {
			return nil, nil, &fs.PathError{Op: "open", Path: u.String(), Err: fs.ErrPermission}
		}
		return nil, nil, repository.ErrOperationNotSupported
	}

	closeParcel := func() error {
		return app.RunOnJVM(func(_, env, ctx uintptr) error {
			C.closeFileDescriptor(C.uintptr_t(env), C.uintptr_t(ctx), pfd)
			return nil
		})
	}

	f := os.NewFile(uintptr(fd), u.String())
	if err = intRepo.CheckSeekable(f); err != nil {
		_ = f.Close()
		_ = closeParcel()
		return nil, nil, err
	}

	return f, closeParcel, nil
}

func saveStream(uri string, truncate bool) unsafe.Pointer {
	uriStr := C.CString(uri)
	defer C.free(unsafe.Pointer(uriStr))

	var stream unsafe.Pointer
	app.RunOnJVM(func(_, env, ctx uintptr) error {
		streamPtr := C.saveStream(C.uintptr_t(env), C.uintptr_t(ctx), uriStr, C.bool(truncate))
		if streamPtr == C.NULL {
			return os.ErrNotExist
		}

		stream = unsafe.Pointer(streamPtr)
		return nil
	})
	return stream
}

func nativeFileSave(f *fileSave, truncate bool) (io.WriteCloser, error) {
	if f.uri == nil || f.uri.String() == "" {
		return nil, nil
	}

	ret := saveStream(f.uri.String(), truncate)
	if ret == nil {
		return nil, storage.ErrNotExists
	}

	stream := &javaStream{}
	stream.stream = ret
	return stream, nil
}

// Declare conformity to WriteCloser interface
var _ io.WriteCloser = (*javaStream)(nil)

func (s *javaStream) Write(p []byte) (int, error) {
	s.mu.Lock()
	if s.closed || s.stream == nil {
		s.mu.Unlock()
		return 0, errStreamClosed
	}
	stream := s.stream
	s.mu.Unlock()

	err := app.RunOnJVM(func(_, env, ctx uintptr) error {
		C.writeStream(C.uintptr_t(env), C.uintptr_t(ctx), stream, (*C.char)(C.CBytes(p)), C.int(len(p)))
		return nil
	})

	return len(p), err
}

func deleteURI(u fyne.URI) error {
	uriStr := C.CString(u.String())
	defer C.free(unsafe.Pointer(uriStr))

	ok := false
	app.RunOnJVM(func(_, env, ctx uintptr) error {
		ok = bool(C.deleteURI(C.uintptr_t(env), C.uintptr_t(ctx), uriStr))
		return nil
	})

	if !ok {
		return errors.New("failed to delete file " + u.String())
	}
	return nil
}

func existsURI(uri fyne.URI) (bool, error) {
	uriStr := C.CString(uri.String())
	defer C.free(unsafe.Pointer(uriStr))

	ok := false
	app.RunOnJVM(func(_, env, ctx uintptr) error {
		ok = bool(C.existsURI(C.uintptr_t(env), C.uintptr_t(ctx), uriStr))
		return nil
	})

	return ok, nil
}

func registerRepository(d *driver) {
	repo := &mobileFileRepo{}
	repository.Register(fyne.URISchemeFile, repo)
	repository.Register("content", repo)
}
