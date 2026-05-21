//go:build !linux

package process

// SetSubreaper no-op di platform non-Linux.
// Di Linux, nyetel calling process biar jadi subreaper.
func SetSubreaper() error {
	return nil
}
