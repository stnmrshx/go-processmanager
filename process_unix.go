//go:build unix

package process

import (
	"syscall"
	"time"
)

// getSysProcAttr return syscall attrs spesifik platform buat bikin process
func getSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		Setpgid: true, // Bikin process group baru di Unix
	}
}

// killProcess nge-send signal ke proses atau process group
func killProcess(pid int, signal syscall.Signal, killProcessGroup bool) error {
	target := pid
	if killProcessGroup {
		// Pake PID negatif buat targetin seluruh process group di Unix
		target = -pid
	}
	return syscall.Kill(target, signal)
}

// reapChildren nungguin dan nge-reap child processes yang orphan
// Dipanggil pas process manager lagi jalankan role subreaper
func (p *Process) reapChildren() {
	for {
		// Nungguin anak proses mana aja dengan WNOHANG (non-blocking)
		var status syscall.WaitStatus
		pid, err := syscall.Wait4(-1, &status, syscall.WNOHANG, nil)
		
		// Kalau berhasil nge-reap satu anak, langsung lanjut loop buat
		// cek anak-anak lainnya
		if err == nil && pid > 0 {
			continue
		}
		
		// Nggak ada anak buat di-reap sekarang (ECHILD artinya nggak ada anak, pid == 0 artinya anak belum ready)
		if err == syscall.ECHILD || pid == 0 {
			// Cek lagi apakah proses utama masih on
			// Kalau udah mati, reaper bisa langsung keluar
			if p.proc == nil || !p.IsAlive() {
				return
			}
			// Tidur bentar sebelum cek lagi biar gak busy-wait terus
			time.Sleep(100 * time.Millisecond)
			continue
		}
		
		// Kalau error lain, keluar dari reaper
		if err != nil {
			return
		}
	}
}
