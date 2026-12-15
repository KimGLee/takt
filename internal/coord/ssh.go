package coord

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"takt.now/takt/internal/link"
	"takt.now/takt/internal/model"
	"takt.now/takt/internal/store"
	"takt.now/takt/internal/worker"
)

const (
	sshUpgrade     = "takt-ssh"
	sshIdleTimeout = 5 * time.Minute
)

type sshConnections struct {
	sync.Mutex
	active map[*sshSession]struct{}
	starts []sshStart
}

type sshStart struct {
	source string
	at     time.Time
}

type sshSession struct {
	grant  store.SSHAccess
	cancel context.CancelFunc
}

// stopMatching is called with the SSH lock held. Closing the context stops
// both halves of a connection, including one still opening on the worker.
func (s *sshConnections) stopMatching(matches func(store.SSHAccess) bool) {
	for session := range s.active {
		if matches(session.grant) {
			session.cancel()
		}
	}
}

func (s *sshConnections) stopAll() {
	s.Lock()
	defer s.Unlock()
	s.stopMatching(func(store.SSHAccess) bool { return true })
}

func (s *sshConnections) stopMachine(name string) {
	s.stopMatching(func(grant store.SSHAccess) bool { return grant.Source == name || grant.Target == name })
}

// A replacement keeps its name for scheduling but needs its own SSH
// permissions. The SSH lock covers token checks and stream registration
// so a request holding a revoked token cannot slip in.
func (c *Coordinator) authorizeWorker(token string, hello link.Hello) (string, error) {
	c.ssh.Lock()
	defer c.ssh.Unlock()
	return c.tokens.authReplacing(token, hello, func(name string) error {
		if err := c.store.RemoveSSHAccess(name); err != nil {
			return err
		}
		c.ssh.stopMachine(name)
		c.hub.Drop(name)
		return nil
	})
}

type sshAccessRequest struct {
	store.SSHAccess
	Allow bool `json:"allow"`
}

func (c *Coordinator) listSSHAccess(w http.ResponseWriter, _ *http.Request) {
	grants, err := c.store.ListSSHAccess()
	writeJSON(w, grants, err)
}

func (c *Coordinator) setSSHAccess(w http.ResponseWriter, r *http.Request) {
	var in sshAccessRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil ||
		!machineName.MatchString(in.Source) || !machineName.MatchString(in.Target) || in.Source == in.Target {
		http.Error(w, "give two different machine names", http.StatusBadRequest)
		return
	}
	c.ssh.Lock()
	defer c.ssh.Unlock()
	if in.Allow {
		for _, name := range []string{in.Source, in.Target} {
			m, ok, err := c.store.GetMachine(name)
			if err != nil {
				writeJSON(w, nil, err)
				return
			}
			if !ok || m.EphemeralJob != "" || name == legacyLocal {
				http.Error(w, fmt.Sprintf("%s is not a permanent fleet machine", name), http.StatusBadRequest)
				return
			}
		}
	}
	err := c.store.SetSSHAccess(in.SSHAccess, in.Allow)
	if err == nil && !in.Allow {
		c.ssh.stopMatching(func(grant store.SSHAccess) bool { return grant == in.SSHAccess })
	}
	writeJSON(w, struct{}{}, err)
}

func (c *Coordinator) beginSSH(w http.ResponseWriter, r *http.Request, session *sshSession) bool {
	c.ssh.Lock()
	defer c.ssh.Unlock()
	grant := session.grant
	if clientMachine(r) != "" {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if c.tokens.machineFor(token) != grant.Source || c.tokens.oneJob(token) {
			http.Error(w, "this machine's credential cannot start an SSH connection", http.StatusForbidden)
			return false
		}
	}
	allowed, err := c.store.HasSSHAccess(grant)
	if err != nil {
		http.Error(w, "could not check SSH access", http.StatusInternalServerError)
		return false
	}
	if !allowed {
		http.Error(w, fmt.Sprintf("SSH from %s to %s is not allowed", grant.Source, grant.Target), http.StatusForbidden)
		return false
	}

	from, to, newFrom := 0, 0, 0
	for active := range c.ssh.active {
		if active.grant.Source == grant.Source {
			from++
		}
		if active.grant.Target == grant.Target {
			to++
		}
	}
	now := time.Now()
	c.ssh.starts = slices.DeleteFunc(c.ssh.starts, func(start sshStart) bool { return now.Sub(start.at) >= time.Minute })
	for _, start := range c.ssh.starts {
		if start.source == grant.Source {
			newFrom++
		}
	}
	if from >= 4 || to >= 8 || len(c.ssh.active) >= 32 || newFrom >= 12 || len(c.ssh.starts) >= 128 {
		http.Error(w, "too many SSH connections, try again shortly", http.StatusTooManyRequests)
		return false
	}
	if c.ssh.active == nil {
		c.ssh.active = make(map[*sshSession]struct{})
	}
	c.ssh.active[session] = struct{}{}
	c.ssh.starts = append(c.ssh.starts, sshStart{source: grant.Source, at: now})
	return true
}

func (c *Coordinator) connectSSH(w http.ResponseWriter, r *http.Request) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), sshUpgrade) || r.ProtoMajor != 1 || r.ContentLength != 0 || r.URL.RawQuery != "" {
		http.Error(w, "expected a Takt SSH upgrade with no body or query", http.StatusUpgradeRequired)
		return
	}
	source := clientMachine(r)
	if source == "" {
		source = c.selfName()
	}
	target := r.PathValue("target")
	if !machineName.MatchString(source) || !machineName.MatchString(target) || source == target {
		http.Error(w, "give two different fleet machines", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	session := &sshSession{grant: store.SSHAccess{Source: source, Target: target}, cancel: cancel}
	if !c.beginSSH(w, r, session) {
		return
	}
	defer func() {
		c.ssh.Lock()
		delete(c.ssh.active, session)
		c.ssh.Unlock()
	}()

	// Keep the HTTP response intact until the worker reaches its sshd.
	// An opening error goes to the CLI separately from the SSH stream.
	openTimeout := time.AfterFunc(10*time.Second, cancel)
	defer openTimeout.Stop()
	in, feed := io.Pipe()
	defer in.Close()
	defer feed.Close()
	stream := &sshResponse{
		open: func() (*idleSSHConn, error) {
			if !openTimeout.Stop() || ctx.Err() != nil {
				return nil, errors.New("opening the SSH connection was interrupted")
			}
			if _, err := c.store.AddEvent(model.Event{
				Machine: target, Kind: "ssh", Text: fmt.Sprintf("SSH connection from %s to %s", source, target),
			}); err != nil {
				return nil, fmt.Errorf("record the SSH connection: %w", err)
			}
			conn, rw, err := http.NewResponseController(w).Hijack()
			if err != nil {
				return nil, err
			}
			stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
			return &idleSSHConn{Conn: conn, reader: rw.Reader, headers: rw.Writer, stop: stop}, nil
		},
		start: func(conn *idleSSHConn) {
			go func() {
				defer cancel()
				_, err := io.Copy(feed, conn)
				_ = feed.CloseWithError(err)
			}()
		},
	}
	defer func() {
		if stream.conn != nil {
			stream.conn.stop()
			_ = stream.conn.Close()
		}
	}()
	stop := context.AfterFunc(ctx, func() {
		_ = in.Close()
		_ = feed.Close()
	})
	defer stop()

	err := c.hub.Call(ctx, target, []string{"connect-ssh"}, in, stream, nil)
	if stream.conn == nil {
		if err == nil {
			err = errors.New("worker closed the connection before SSH was ready")
		}
		http.Error(w, err.Error(), http.StatusBadGateway)
	}
}

type sshResponse struct {
	conn  *idleSSHConn
	open  func() (*idleSSHConn, error)
	start func(*idleSSHConn)
}

func (s *sshResponse) Write(p []byte) (int, error) {
	if s.conn != nil {
		return s.conn.Write(p)
	}
	if len(p) == 0 {
		return 0, nil
	}
	if p[0] != worker.SSHReady {
		return 0, errors.New("worker did not confirm the SSH connection")
	}
	conn, err := s.open()
	if err != nil {
		return 0, err
	}
	s.conn = conn
	if err := conn.refreshDeadline(); err != nil {
		return 0, err
	}
	if _, err := fmt.Fprintf(conn.headers, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: %s\r\n\r\n", sshUpgrade); err != nil {
		return 0, err
	}
	if err := conn.headers.Flush(); err != nil {
		return 0, err
	}
	s.start(conn)
	n, err := conn.Write(p[1:])
	return n + 1, err
}

type idleSSHConn struct {
	net.Conn
	reader  *bufio.Reader
	headers *bufio.Writer
	stop    func() bool
}

func (c *idleSSHConn) refreshDeadline() error { return c.SetDeadline(time.Now().Add(sshIdleTimeout)) }

func (c *idleSSHConn) Read(p []byte) (int, error) {
	n, err := c.reader.Read(p)
	if n > 0 && err == nil {
		err = c.refreshDeadline()
	}
	return n, err
}

func (c *idleSSHConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	if n > 0 && err == nil {
		err = c.refreshDeadline()
	}
	return n, err
}

func (c *Client) ConnectSSH(ctx context.Context, target string, in io.Reader, out io.Writer) error {
	req, err := c.newRequest(ctx, http.MethodPost, "/connect/"+url.PathEscape(target), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", sshUpgrade)
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusSwitchingProtocols {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("SSH to %s: %s", target, strings.TrimSpace(string(msg)))
	}
	conn, ok := resp.Body.(io.ReadWriteCloser)
	if !ok || !strings.EqualFold(resp.Header.Get("Upgrade"), sshUpgrade) {
		return errors.New("coordinator did not open a Takt SSH connection")
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if in != nil {
		go func() { _, _ = io.Copy(conn, in) }()
	}
	_, err = io.Copy(out, conn)
	return err
}

func (c *Client) SetSSHAccess(ctx context.Context, source, target string, allow bool) error {
	var result struct{}
	return c.doJSON(ctx, http.MethodPost, "/connect-access", sshAccessRequest{
		SSHAccess: store.SSHAccess{Source: source, Target: target}, Allow: allow,
	}, &result)
}

func (c *Client) ListSSHAccess(ctx context.Context) ([]store.SSHAccess, error) {
	var result []store.SSHAccess
	err := c.doJSON(ctx, http.MethodGet, "/connect-access", nil, &result)
	return result, err
}

// herdrTargets exposes only the caller's outgoing grants. Keep disconnected
// targets in the list so a sleeping worker doesn't lose its registration.
func (c *Coordinator) herdrTargets(w http.ResponseWriter, r *http.Request) {
	source := clientMachine(r)
	if source == "" {
		source = c.selfName()
	}
	if !machineName.MatchString(source) {
		http.Error(w, "cannot identify this fleet machine", http.StatusConflict)
		return
	}
	grants, err := c.store.ListSSHAccess()
	if err != nil {
		writeJSON(w, nil, err)
		return
	}
	targets := map[string]bool{}
	for _, grant := range grants {
		if grant.Source != source {
			continue
		}
		m, ok, err := c.store.GetMachine(grant.Target)
		if err != nil {
			writeJSON(w, nil, err)
			return
		}
		if ok && m.EphemeralJob == "" && !m.Paused() {
			targets[m.Name] = c.hub.Connected(m.Name)
		}
	}
	writeJSON(w, targets, nil)
}

// HerdrTargets maps permitted machines to whether their worker is linked.
func (c *Client) HerdrTargets(ctx context.Context) (map[string]bool, error) {
	var targets map[string]bool
	err := c.doJSON(ctx, http.MethodGet, "/herdr/targets", nil, &targets)
	if err == nil && targets == nil {
		err = errors.New("coordinator returned no Herdr Core inventory")
	}
	return targets, err
}
