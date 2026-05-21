//go:build linux

package process

import "golang.org/x/sys/unix"

// SetSubreaper nyetel calling process biar jadi subreaper.
// Subreaper itu jalanin peran init(1) buat descendant processes-nya.
// Pas proses jadi orphan (parent langsungnya terminate), dia bakal
// di-reparent ke subreaper ancestor yang masih on terdekat.
// Ini berguna di lingkungan containerized buat memastikan cleanup yang bener
// dari child processes yang orphan.
func SetSubreaper() error {
	return unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0)
}
