package main

import (
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	pollInterval = 400 * time.Millisecond
	debounce     = 300 * time.Millisecond
)

func main() {
	root, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	// Allow running from repo root: go run ./api/cmd/watch
	if _, err := os.Stat(filepath.Join(root, "cmd", "server")); err != nil {
		if _, err2 := os.Stat(filepath.Join(root, "api", "cmd", "server")); err2 == nil {
			root = filepath.Join(root, "api")
			if err := os.Chdir(root); err != nil {
				log.Fatal(err)
			}
		}
	}

	log.Printf("watch: %s → go run ./cmd/server", root)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	var (
		cmd      *exec.Cmd
		lastHash string
		pending  time.Time
	)

	start := func() {
		if cmd != nil && cmd.Process != nil {
			stop(cmd)
		}
		c := exec.Command("go", "run", "./cmd/server")
		c.Dir = root
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		c.Env = os.Environ()
		c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := c.Start(); err != nil {
			log.Printf("watch: start failed: %v", err)
			cmd = nil
			return
		}
		cmd = c
		go func(c *exec.Cmd) {
			err := c.Wait()
			if cmd == c {
				if err != nil {
					log.Printf("watch: server exited: %v", err)
				}
			}
		}(c)
	}

	hash, err := scanHash(root)
	if err != nil {
		log.Fatal(err)
	}
	lastHash = hash
	start()

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-sigCh:
			log.Print("watch: shutting down")
			if cmd != nil {
				stop(cmd)
			}
			return
		case now := <-ticker.C:
			h, err := scanHash(root)
			if err != nil {
				log.Printf("watch: scan: %v", err)
				continue
			}
			if h != lastHash {
				lastHash = h
				pending = now.Add(debounce)
			}
			if !pending.IsZero() && !now.Before(pending) {
				pending = time.Time{}
				log.Print("watch: reload")
				start()
			}
		}
	}
}

func stop(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	pgid, err := syscall.Getpgid(cmd.Process.Pid)
	if err == nil {
		_ = syscall.Kill(-pgid, syscall.SIGTERM)
	} else {
		_ = cmd.Process.Signal(syscall.SIGTERM)
	}
	done := make(chan struct{})
	go func() {
		_, _ = cmd.Process.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		if err == nil {
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
		} else {
			_ = cmd.Process.Kill()
		}
		<-done
	}
}

func scanHash(root string) (string, error) {
	var b strings.Builder
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			switch name {
			case ".git", "data", "tmp", "vendor", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") && name != "go.mod" && name != "go.sum" && name != ".env" {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		b.WriteString(rel)
		b.WriteByte(':')
		b.WriteString(info.ModTime().UTC().Format(time.RFC3339Nano))
		b.WriteByte(':')
		b.WriteString(itoa(info.Size()))
		b.WriteByte('|')
		return nil
	})
	return b.String(), err
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
