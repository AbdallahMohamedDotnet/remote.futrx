package tests

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/sshexec"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// The remote tests prove the transport only: the stand-in commands they run
// speak the real adapters' wire formats, but they are not the real CLIs.

// remoteGatewayUser is the user name the in-process gateway accepts; like a
// gateway's access token, the name alone authenticates.
const remoteGatewayUser = "sbx#tok3n-s3cret"

// remoteNoise is what the gateway's shell prints before every command, as a
// login shell's rc file would.
const remoteNoise = "rc-file noise on stdout\n"

// remoteServer is one test SSH server and the host description that reaches
// it through a proxy the tests can cut.
type remoteServer struct {
	name  string
	host  service.RemoteHost
	proxy *remoteProxy
	// secrets are strings that must never appear in any command line.
	secrets []string
	// banner is text the server sends before authentication, or "".
	banner string
}

// remoteProxy forwards TCP connections to target. Cut closes every
// connection; BlackHole keeps them open but drops all data.
type remoteProxy struct {
	listener net.Listener
	target   string
	mu       sync.Mutex
	conns    []net.Conn
	hole     atomic.Bool
	// accepted counts the connections the proxy has taken.
	accepted atomic.Int64
}

// remoteGateway is an in-process SSH server that behaves like a minimal
// gateway: it authenticates the user by name, runs each command with bash,
// and on a dropped connection only closes the command's stdin. It kills
// nothing, which is the pessimistic case.
type remoteGateway struct {
	listener net.Listener
	config   *ssh.ServerConfig
	home     string
	noise    string
	// env is added to every command's environment, as a sandbox's own
	// environment would hold values the caller did not send.
	env []string
}

// remoteKeyPair returns a fresh ed25519 key as its SSH signer, the PEM of
// its private key, and its public key in "type base64" form.
func remoteKeyPair(t *testing.T) (ssh.Signer, []byte, string) {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(private, "")
	if err != nil {
		t.Fatal(err)
	}
	public := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	return signer, pem.EncodeToMemory(block), public
}

// remoteFreePort returns a TCP port nothing listens on.
func remoteFreePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// remoteWaitFor polls check every 20 ms until it is true or the deadline
// passes, and reports whether it became true.
func remoteWaitFor(deadline time.Duration, check func() bool) bool {
	end := time.Now().Add(deadline)
	for {
		if check() {
			return true
		}
		if time.Now().After(end) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// remoteStartProxy starts a proxy to target.
func remoteStartProxy(t *testing.T, target string) *remoteProxy {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &remoteProxy{listener: l, target: target}
	go p.accept()
	t.Cleanup(func() { _ = l.Close(); p.Cut() })
	return p
}

// port returns the proxy's port.
func (p *remoteProxy) port() int {
	return p.listener.Addr().(*net.TCPAddr).Port
}

// accept serves connections until the listener closes.
func (p *remoteProxy) accept() {
	for {
		client, err := p.listener.Accept()
		if err != nil {
			return
		}
		server, err := net.Dial("tcp", p.target)
		if err != nil {
			_ = client.Close()
			continue
		}
		p.accepted.Add(1)
		p.mu.Lock()
		p.conns = append(p.conns, client, server)
		p.mu.Unlock()
		go p.pipe(client, server)
		go p.pipe(server, client)
	}
}

// pipe copies from src to dst, discarding the data while the proxy is a
// black hole.
func (p *remoteProxy) pipe(dst, src net.Conn) {
	buf := make([]byte, 32<<10)
	for {
		n, err := src.Read(buf)
		if n > 0 && !p.hole.Load() {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				err = werr
			}
		}
		if err != nil {
			_ = dst.Close()
			_ = src.Close()
			return
		}
	}
}

// Cut closes every connection through the proxy.
func (p *remoteProxy) Cut() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range p.conns {
		_ = c.Close()
	}
	p.conns = nil
}

// BlackHole stops forwarding without closing anything.
func (p *remoteProxy) BlackHole() {
	p.hole.Store(true)
}

// remoteStartGateway starts the in-process gateway and returns its server.
func remoteStartGateway(t *testing.T) *remoteServer {
	t.Helper()
	return remoteStartGatewayWith(t, nil)
}

// remoteStartGatewayWith starts the in-process gateway, whose commands also
// have the environment entries env, and returns its server.
func remoteStartGatewayWith(t *testing.T, env []string) *remoteServer {
	t.Helper()
	return remoteStartGatewayNoise(t, env, "printf '"+strings.TrimSuffix(remoteNoise, "\n")+"\\n'\n")
}

// remoteStartGatewayNoise starts the in-process gateway whose shell runs the
// script noise (bash's BASH_ENV) before every command, as a login shell's rc
// file would, and whose commands also have the environment entries env.
func remoteStartGatewayNoise(t *testing.T, env []string, noiseScript string) *remoteServer {
	t.Helper()
	signer, _, public := remoteKeyPair(t)
	config := &ssh.ServerConfig{
		NoClientAuth: true,
		NoClientAuthCallback: func(meta ssh.ConnMetadata) (*ssh.Permissions, error) {
			if meta.User() != remoteGatewayUser {
				return nil, errors.New("denied")
			}
			return &ssh.Permissions{}, nil
		},
		// A key is never accepted, but offering the method makes a wrong
		// login end with a clear refusal, as a real gateway's does, rather
		// than a silently closed connection.
		PublicKeyCallback: func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) {
			return nil, errors.New("denied")
		},
	}
	config.AddHostKey(signer)
	home := t.TempDir()
	noise := filepath.Join(home, "bash_env")
	if err := os.WriteFile(noise, []byte(noiseScript), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	g := &remoteGateway{listener: l, config: config, home: home, noise: noise, env: env}
	go g.accept()
	t.Cleanup(func() { _ = l.Close() })
	proxy := remoteStartProxy(t, l.Addr().String())
	return &remoteServer{
		name: "gateway", proxy: proxy, secrets: []string{remoteGatewayUser, "s3cret"},
		host: service.RemoteHost{
			Address: "127.0.0.1", Port: proxy.port(), User: remoteGatewayUser, HostKeys: []string{public},
			UserHome: home, Workspace: remoteMkdir(t),
		},
	}
}

// remoteMkdir returns a new folder whose path has no links in it.
func remoteMkdir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// accept serves connections until the listener closes.
func (g *remoteGateway) accept() {
	for {
		conn, err := g.listener.Accept()
		if err != nil {
			return
		}
		go g.serve(conn)
	}
}

// serve runs one SSH connection.
func (g *remoteGateway) serve(conn net.Conn) {
	server, channels, requests, err := ssh.NewServerConn(conn, g.config)
	if err != nil {
		_ = conn.Close()
		return
	}
	defer server.Close()
	go ssh.DiscardRequests(requests)
	for incoming := range channels {
		if incoming.ChannelType() != "session" {
			_ = incoming.Reject(ssh.UnknownChannelType, "only sessions")
			continue
		}
		channel, requests, err := incoming.Accept()
		if err != nil {
			continue
		}
		go g.session(channel, requests)
	}
}

// session runs the one exec request of a channel.
func (g *remoteGateway) session(channel ssh.Channel, requests <-chan *ssh.Request) {
	defer channel.Close()
	for request := range requests {
		if request.Type != "exec" || len(request.Payload) < 4 {
			_ = request.Reply(false, nil)
			continue
		}
		length := binary.BigEndian.Uint32(request.Payload)
		if int(length) != len(request.Payload)-4 {
			_ = request.Reply(false, nil)
			continue
		}
		_ = request.Reply(true, nil)
		g.run(channel, string(request.Payload[4:]))
		return
	}
}

// run runs command with bash and relays its streams. When the channel's
// input ends, only the command's stdin is closed; nothing is killed and the
// output keeps being read.
func (g *remoteGateway) run(channel ssh.Channel, command string) {
	cmd := exec.Command("bash", "-c", command)
	cmd.Env = append([]string{"HOME=" + g.home, "PATH=" + os.Getenv("PATH"), "BASH_ENV=" + g.noise, "USER=sbx"}, g.env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		return
	}
	go func() {
		_, _ = io.Copy(stdin, channel)
		_ = stdin.Close()
	}()
	var copies sync.WaitGroup
	relay := func(dst io.Writer, src io.Reader) {
		defer copies.Done()
		if _, err := io.Copy(dst, src); err != nil {
			_, _ = io.Copy(io.Discard, src)
		}
	}
	copies.Add(2)
	go relay(channel, stdout)
	go relay(channel.Stderr(), stderr)
	copies.Wait()
	status := 0
	if err := cmd.Wait(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			status = exit.ExitCode()
		}
	}
	_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{uint32(status)}))
}

// remoteStartOpenSSH starts an unprivileged OpenSSH server on loopback with
// a banner, and returns its server, or skips the test when there is none.
func remoteStartOpenSSH(t *testing.T) *remoteServer {
	t.Helper()
	const sshd = "/usr/sbin/sshd"
	if _, err := os.Stat(sshd); err != nil {
		t.Skip("sshd is not installed")
	}
	current, err := user.Current()
	if err != nil || !regexp.MustCompile(`^[A-Za-z0-9._-]+$`).MatchString(current.Username) {
		t.Skip("the current user name cannot sign in")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, hostPEM, hostPublic := remoteKeyPair(t)
	_, clientPEM, clientPublic := remoteKeyPair(t)
	write := func(name string, content []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	hostKey := write("host_key", hostPEM)
	authorized := write("authorized_keys", []byte(clientPublic+"\n"))
	const banner = "SERVER BANNER MUST NOT REACH THE CALLER\n"
	bannerFile := write("banner", []byte(banner))
	port := remoteFreePort(t)
	config := write("sshd_config", []byte(strings.Join([]string{
		"ListenAddress 127.0.0.1", "Port " + strconv.Itoa(port), "HostKey " + hostKey,
		"PidFile " + filepath.Join(dir, "sshd.pid"), "AuthorizedKeysFile " + authorized,
		"PubkeyAuthentication yes", "PasswordAuthentication no", "KbdInteractiveAuthentication no",
		"UsePAM no", "StrictModes no", "LogLevel ERROR", "Banner " + bannerFile,
		"PermitUserEnvironment no", "AllowUsers " + current.Username, "MaxStartups 100:30:200", "",
	}, "\n")))
	cmd := exec.Command(sshd, "-D", "-e", "-f", config)
	logFile, err := os.Create(filepath.Join(dir, "sshd.log"))
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		t.Skipf("sshd cannot start: %v", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait(); _ = logFile.Close() })
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	if !remoteWaitFor(10*time.Second, func() bool {
		c, err := net.DialTimeout("tcp", address, time.Second)
		if err == nil {
			_ = c.Close()
		}
		return err == nil
	}) {
		log, _ := os.ReadFile(logFile.Name())
		t.Skipf("sshd did not start: %s", log)
	}
	proxy := remoteStartProxy(t, address)
	return &remoteServer{
		name: "openssh", proxy: proxy, banner: strings.TrimSpace(banner), secrets: []string{strings.Split(string(clientPEM), "\n")[1][:30]},
		host: service.RemoteHost{
			Address: "127.0.0.1", Port: proxy.port(), User: current.Username, HostKeys: []string{hostPublic},
			PrivateKey: clientPEM, UserHome: current.HomeDir, Workspace: remoteMkdir(t),
		},
	}
}

// remoteServers runs body once for each available server, as a subtest.
func remoteServers(t *testing.T, body func(t *testing.T, server *remoteServer)) {
	t.Helper()
	t.Run("gateway", func(t *testing.T) { body(t, remoteStartGateway(t)) })
	t.Run("openssh", func(t *testing.T) { body(t, remoteStartOpenSSH(t)) })
}

// open returns a Runner for the server, closed when the test ends.
func (s *remoteServer) open(t *testing.T) *sshexec.Runner {
	t.Helper()
	runner, err := sshexec.Open(s.host)
	if err != nil {
		t.Fatalf("Open() = %v", err)
	}
	t.Cleanup(func() { _ = runner.Close() })
	return runner
}

// remoteResult is what one finished remote command produced.
type remoteResult struct {
	stdout, stderr []byte
	err            error
}

// exitCode returns the command's exit status, 0 for success, or -1 when it
// failed without one.
func (r remoteResult) exitCode() int {
	if r.err == nil {
		return 0
	}
	var exit *exec.ExitError
	if errors.As(r.err, &exit) {
		return exit.ExitCode()
	}
	return -1
}

// remoteRun runs spec on runner with stdin and a 60 second limit.
func remoteRun(t *testing.T, runner *sshexec.Runner, spec harnessruntime.RemoteCommandSpec, stdin io.Reader) remoteResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := runner.Command(ctx, spec)
	var out, errOut strings.Builder
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &out, &errOut
	err := cmd.Run()
	return remoteResult{stdout: []byte(out.String()), stderr: []byte(errOut.String()), err: err}
}

// remoteProcessesWith returns the process IDs whose command line contains
// marker, found in /proc; the calling test never has it on its own.
func remoteProcessesWith(marker string) []int {
	entries, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	var pids []int
	for _, entry := range entries {
		data, err := os.ReadFile(entry)
		if err != nil || !strings.Contains(string(data), marker) {
			continue
		}
		pid, _ := strconv.Atoi(strings.Split(entry, "/")[2])
		if pid != os.Getpid() {
			pids = append(pids, pid)
		}
	}
	return pids
}
