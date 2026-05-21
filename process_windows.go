//go:build windows

package process

import (
	"os"
	"syscall"
)

// getSysProcAttr return syscall attrs spesifik platform buat bikin process
func getSysProcAttr() *syscall.SysProcAttr {
	// Windows nggak support process group se-macem Unix
	return &syscall.SysProcAttr{}
}

// killProcess nge-send signal ke proses di Windows
func killProcess(pid int, signal syscall.Signal, killProcessGroup bool) error {
	// Di Windows harus pake os.FindProcess dan Kill
	// Process group support-nya beda dikit
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return proc.Kill()
}

// reapChildren itu no-op di Windows
// Windows nggak punya konsep zombie proses se-macem Unix
func (p *Process) reapChildren() {
	// No-op aja di Windows
}
