//go:build !migrated_fynedo

package async

// Clear deletes all the entries, resulting in an empty Map.
func (m *Map[K, V]) Clear() {
	m.Map.Clear()
}
