//go:build !windows && !linux

package bluetooth

// NewNativeBackend falls back to MockBackend on unsupported OSes (macOS/BSD).
func NewNativeBackend() Backend {
	return NewMockBackend()
}
