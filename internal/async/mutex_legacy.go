//go:build legacy_fynedo

package async

import "sync"

// Mutex is an alias for sync.Mutex on legacy_fynedo builds.
// In standard builds it is a no-op.
type Mutex = sync.Mutex
