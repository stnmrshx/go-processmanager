package process

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

type Process struct {
	config Config
	proc   *os.Process
	PID    string
	done   chan struct{}
}

// New nyusun process baru pake options
func New(p ...Option) *Process {
	c := DefaultConfig()
	c.Apply(p...)

	return &Process{
		config: *c,
		done:   make(chan struct{}),
	}
}

// Done ngasilin channel yang ditutup pas process udah exit
// (entah clean atau karena Wait return error). Aman dipake sebelum Run dipanggil;
// channel baru ditutup setelah process beneran jalan dan exit.
//
// Setelah Done ditutup, ExitCode nampilin statusnya. Kalau
// process exit karena Wait return error, file "error"
// di StateDir ngasih pesennya dan ExitCode bakal return error.
func (p *Process) Done() <-chan struct{} {
	return p.done
}

func (p *Process) path(pa string) string {
	return filepath.Join(p.config.StateDir, pa)
}

// StateDir ngambil direktori state process
func (p *Process) StateDir() string {
	return p.config.StateDir
}

// StdoutPath ngambil file tempat stdout di-append
func (p *Process) StdoutPath() string {
	return p.path("stdout")
}

// StderrPath ngambil file tempat stderr di-append
func (p *Process) StderrPath() string {
	return p.path("stderr")
}

func (p *Process) readPID() (string, error) {
	b, err := os.ReadFile(
		p.path("pid"),
	)
	if err != nil {
		return "", err
	}
	p.PID = string(b)
	return p.PID, nil
}

func (p *Process) writePID() error {
	p.PID = fmt.Sprint(p.proc.Pid)
	return os.WriteFile(
		p.path("pid"),
		[]byte(p.PID),
		os.ModePerm,
	)
}

// Exists nutupin apakah file atau direktori yang dimaksud itu ada.
func exists(name string) bool {
	if _, err := os.Stat(name); err != nil {
		if os.IsNotExist(err) {
			return false
		}
	}
	return true
}

// Run start proses dan return error kalau ada
func (p *Process) Run() error {

	p.readPID()
	if p.proc != nil || p.PID != "" && p.IsAlive() {
		return errors.New("command already started")
	}

	if !exists(p.config.StateDir) {
		err := os.MkdirAll(p.config.StateDir, os.ModePerm)
		if err != nil {
			return err
		}
	}

	// Atur process sekarang jadi subreaper buat manage child processes yang orphan
	// Biar pas child proses terminate, zombie-nya
	// di-reparent ke kita bukan init, cleanup-nya jalan lancar
	if err := SetSubreaper(); err != nil {
		// Error non-fatal - lanjut aja gak pa-pa
		// Bisa fail di non-Linux systems tapi udah ditaksir gitu
	}

	wd := p.config.WorkDir
	if wd == "" {
		var err error
		wd, err = os.Getwd()
		if err != nil {
			return err
		}
	}

	proc := &os.ProcAttr{
		Dir: wd,
		Env: p.config.Environment,
		Files: []*os.File{
			p.config.Stdin,
			NewLog(p.StdoutPath()),
			NewLog(p.StderrPath()),
		},
		Sys: getSysProcAttr(),
	}
	args := append([]string{p.config.Name}, p.config.Args...)
	process, err := os.StartProcess(p.config.Name, args, proc)
	if err != nil {
		return err
	}

	p.proc = process
	p.writePID()
	go p.monitor()
	return nil
}

// IsAlive nutupin proses lagi jalan atau udah mati
func (p *Process) IsAlive() bool {
	p.readPID()
	pid, err := strconv.ParseInt(p.PID, 10, 64)
	if err != nil {
		return false
	}
	proc, err := os.FindProcess(int(pid))
	if err != nil {
		return false
	}
	err = proc.Signal(syscall.Signal(0))
	if err == nil {
		return true
	}
	if err.Error() == "os: process already finished" {
		return false
	}
	errno, ok := err.(syscall.Errno)
	if !ok {
		return false
	}
	switch errno {
	case syscall.ESRCH:
		return false
	case syscall.EPERM:
		return true
	}
	return false
}

// Stop ngaretin proses yang lagi jalan dengan nge-send KillSignal ke PID yang ada di pidfile
func (p *Process) Stop() error {
	pid, err := p.readPID()
	if err != nil {
		return fmt.Errorf("failed to read PID: %w", err)
	}
	if pid == "" {
		return errors.New("stop failed: PID is empty")
	}
	
	// ubah pid string jadi int
	pidInt, err := strconv.ParseInt(pid, 10, 64)
	if err != nil {
		return fmt.Errorf("failed to parse PID %q: %w", pid, err)
	}

	// Tentuin mana signal yang bakal dikirim
	signal := syscall.SIGTERM
	if p.config.KillSignal != nil {
		signal = syscall.Signal(*p.config.KillSignal)
	}

	// Kirim signal awal (SIGTERM atau KillSignal custom)
	if err := killProcess(int(pidInt), signal, p.config.KillProcessGroup); err != nil {
		return fmt.Errorf("failed to send signal %v to process %d: %w", signal, pidInt, err)
	}

	// Tunggu graceful timeout selesai, terus kirim SIGKILL kalau proses masih on
	if p.config.GracefulTimeout > 0 {
		// Tunggu sampe masa graceful timeout kelar
		deadline := time.Now().Add(p.config.GracefulTimeout)
		for time.Now().Before(deadline) {
			if !p.IsAlive() {
				// Proses udah terminate, gak perlu force kill lagi
				p.release()
				return nil
			}
			time.Sleep(100 * time.Millisecond)
		}

		// Kalau masih on setelah masa graceful, kirim SIGKILL
		if p.IsAlive() {
			if err := killProcess(int(pidInt), syscall.SIGKILL, p.config.KillProcessGroup); err != nil {
				return fmt.Errorf("failed to send SIGKILL to process %d: %w", pidInt, err)
			}
		}
	}

	p.release()
	return nil
}

// Release process dan hapus pidfile
func (p *Process) release() {
	if p.proc != nil {
		p.proc.Release()
	}
	p.PID = ""
	os.RemoveAll(p.path("pid"))
}

// ExitCode return exitcode yang nempel sama proses ini
func (p *Process) ExitCode() (string, error) {
	b, err := os.ReadFile(
		p.path("exitcode"),
	)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// Nge-watch proses
func (p *Process) monitor() {
	if p.proc == nil {
		return
	}
	defer close(p.done)

	// Mulai goroutine buat nge-reap child processes yang orphan
	// Ini penting pas kita jalanin role subreaper
	go p.reapChildren()

	status := make(chan *os.ProcessState)
	died := make(chan error)
	go func() {
		state, err := p.proc.Wait()
		if err != nil {
			died <- err
			return
		}

		status <- state
	}()

	select {
	case s := <-status:
		os.WriteFile(
			p.path("exitcode"),
			[]byte(fmt.Sprint(s.ExitCode())),
			os.ModePerm,
		)
	case err := <-died:
		os.WriteFile(
			p.path("error"),
			[]byte(err.Error()),
			os.ModePerm,
		)
		p.release()
	}
}
