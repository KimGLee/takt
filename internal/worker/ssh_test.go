package worker

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSSHWorkerMustOptInAndDisablingClosesConnections(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	marker := filepath.Join(t.TempDir(), "allow-ssh")
	dial := func(context.Context) (net.Conn, error) {
		t.Fatal("disabled worker tried to dial SSH")
		return nil, nil
	}
	if err := serveSSH(ctx, marker, strings.NewReader(""), io.Discard, dial); err == nil {
		t.Fatal("SSH worked before the worker opted in")
	}

	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	worker, peer := net.Pipe()
	defer peer.Close()
	input, write := io.Pipe()
	defer write.Close()
	output, read := io.Pipe()
	defer output.Close()
	go func() {
		defer read.Close()
		_ = serveSSH(ctx, marker, input, read, func(context.Context) (net.Conn, error) { return worker, nil })
	}()
	defer func() { _ = worker.Close() }()
	first := make(chan byte, 1)
	go func() {
		var b [1]byte
		_, err := io.ReadFull(output, b[:])
		if err == nil {
			first <- b[0]
		}
	}()
	select {
	case ready := <-first:
		if ready != SSHReady {
			t.Fatalf("readiness byte = %q", ready)
		}
	case <-ctx.Done():
		t.Fatal("worker never confirmed readiness")
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	_ = peer.SetReadDeadline(time.Now().Add(4 * time.Second))
	if _, err := peer.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("disabling the worker did not close its SSH connection: %v", err)
	}
}
