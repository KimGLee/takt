package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

func sshAccessPath() string {
	return filepath.Join(filepath.Dir(linkConfigPath()), "allow-ssh")
}

// SetSSHAccess changes only this machine. A system install's state directory
// is writable by its service account and administrators.
func SetSSHAccess(allow bool) error {
	marker := sshAccessPath()
	if !allow {
		if err := os.Remove(marker); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if _, err := os.Stat(linkConfigPath()); err != nil {
		return fmt.Errorf("enable SSH on this machine after joining its Takt worker: %w", err)
	}
	f, err := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if errors.Is(err, os.ErrExist) {
		if sshAccessEnabled(marker) {
			return nil
		}
		return fmt.Errorf("%s must be a regular file", marker)
	}
	if err != nil {
		return err
	}
	return f.Close()
}

func sshAccessEnabled(marker string) bool {
	info, err := os.Lstat(marker)
	return err == nil && info.Mode().IsRegular()
}

func connectSSH(ctx context.Context, args []string, in io.Reader, out io.Writer) (any, error) {
	if len(args) != 0 {
		return nil, errArgs
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	return nil, serveSSH(ctx, sshAccessPath(), in, out, func(ctx context.Context) (net.Conn, error) {
		return dialer.DialContext(ctx, "tcp4", "127.0.0.1:22")
	})
}

func serveSSH(ctx context.Context, marker string, in io.Reader, out io.Writer, dial func(context.Context) (net.Conn, error)) error {
	if !sshAccessEnabled(marker) {
		return errors.New("SSH through Takt is disabled on this machine")
	}
	conn, err := dial(ctx)
	if err != nil {
		return fmt.Errorf("reach local sshd: %w", err)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	// The coordinator consumes this byte before upgrading the CLI connection.
	if _, err := out.Write([]byte{SSHReady}); err != nil {
		return err
	}

	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if !sshAccessEnabled(marker) {
					_ = conn.Close()
					return
				}
			}
		}
	}()
	go func() {
		_, err := io.Copy(conn, in)
		if tcp, ok := conn.(*net.TCPConn); ok && err == nil {
			_ = tcp.CloseWrite()
		} else {
			_ = conn.Close()
		}
	}()
	_, err = io.Copy(out, conn)
	return err
}

// SSHReady is the worker's first byte after it has connected to sshd.
const SSHReady byte = 0
