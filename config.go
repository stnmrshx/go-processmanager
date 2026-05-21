package process

import (
	"os"
	"time"
)

type Option func(cfg *Config) error

type Config struct {
	Name             string
	Args             []string
	Combined         bool
	StateDir         string
	KillSignal       *int
	Environment      []string
	Stdin            *os.File
	WorkDir          string
	GracefulTimeout  time.Duration // Waktu nunggu setelah SIGTERM sebelum SIGKILL
	KillProcessGroup bool          // Ngekill seluruh process group atau tidak (default on)
}

func DefaultConfig() *Config {
	return &Config{
		Environment:      os.Environ(),
		KillProcessGroup: true,         // Default ngekill process group
		GracefulTimeout:  15 * time.Second, // Default masa graceful 15 detik
	}
}

// Apply nyusun options yang diberikan ke config, return error pertama
// kalau ada.
func (cfg *Config) Apply(opts ...Option) error {
	for _, opt := range opts {
		if opt == nil {
			continue
		}
		if err := opt(cfg); err != nil {
			return err
		}
	}
	return nil
}
