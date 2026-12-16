package tests

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/ssh"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/sshexec"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// remoteConfigHost returns a valid host whose user and private key are
// recognisable in any output, and the host key it pins.
func remoteConfigHost(t *testing.T) (service.RemoteHost, string) {
	t.Helper()
	_, hostPublic := remoteHostKey(t)
	_, clientPEM, _ := remoteKeyPair(t)
	return service.RemoteHost{
		Address: "127.0.0.1", Port: 2222, User: remoteGatewayUser, HostKeys: []string{hostPublic},
		PrivateKey: clientPEM, UserHome: "/home/sbx", Workspace: "/home/sbx/work",
	}, hostPublic
}

// remoteHostKey returns a fresh key's signer and its public key as "type base64".
func remoteHostKey(t *testing.T) (ssh.Signer, string) {
	t.Helper()
	signer, _, public := remoteKeyPair(t)
	return signer, public
}

// remoteHostileHosts returns, by name, changes that make a valid host
// unusable or dangerous: each must be refused before any file is written.
func remoteHostileHosts(t *testing.T) map[string]func(h *service.RemoteHost) {
	t.Helper()
	signer, public := remoteHostKey(t)
	certificate := &ssh.Certificate{Key: signer.PublicKey(), CertType: ssh.HostCert, ValidBefore: ssh.CertTimeInfinity}
	if err := certificate.SignCert(rand.Reader, signer); err != nil {
		t.Fatal(err)
	}
	certificateLine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(certificate)))
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := ssh.MarshalPrivateKeyWithPassphrase(private, "", []byte("passphrase"))
	if err != nil {
		t.Fatal(err)
	}
	encryptedPEM := pem.EncodeToMemory(encrypted)
	address := func(a string) func(h *service.RemoteHost) { return func(h *service.RemoteHost) { h.Address = a } }
	user := func(u string) func(h *service.RemoteHost) { return func(h *service.RemoteHost) { h.User = u } }
	port := func(p int) func(h *service.RemoteHost) { return func(h *service.RemoteHost) { h.Port = p } }
	keys := func(k ...string) func(h *service.RemoteHost) { return func(h *service.RemoteHost) { h.HostKeys = k } }
	home := func(p string) func(h *service.RemoteHost) { return func(h *service.RemoteHost) { h.UserHome = p } }
	work := func(p string) func(h *service.RemoteHost) { return func(h *service.RemoteHost) { h.Workspace = p } }
	private1 := func(k string) func(h *service.RemoteHost) {
		return func(h *service.RemoteHost) { h.PrivateKey = []byte(k) }
	}
	return map[string]func(h *service.RemoteHost){
		"address is an option":      address("-oProxyCommand=x"),
		"address has a space":       address("a b"),
		"address has a token":       address("a%h"),
		"address has a newline":     address("a\nb"),
		"address is empty":          address(""),
		"address has a user part":   address("user@host"),
		"address has a scope":       address("fe80::1%eth0"),
		"user has a newline":        user("a\nb"),
		"user has a quote":          user(`a"b`),
		"user has a space":          user("a b"),
		"user starts with a dash":   user("-x"),
		"user has a dollar":         user("a$b"),
		"user has a percent":        user("a%b"),
		"user is empty":             user(""),
		"port is zero":              port(0),
		"port is too big":           port(65536),
		"port is negative":          port(-1),
		"host key has options":      keys(`command="x" ` + public),
		"host key has a marker":     keys("@cert-authority " + public),
		"host key has a newline":    keys(public + "\n" + public),
		"host key has a comment":    keys(public + " comment"),
		"host key is a certificate": keys(certificateLine),
		"host key is junk":          keys("ssh-ed25519 AAAA"),
		"host keys are empty":       keys(),
		"private key is junk":       private1("-----BEGIN OPENSSH PRIVATE KEY-----\nnot a key\n-----END OPENSSH PRIVATE KEY-----\n"),
		"private key is encrypted":  private1(string(encryptedPEM)),
		"home is relative":          home("home/sbx"),
		"home is unclean":           home("/home/../sbx"),
		"home has doubled slashes":  home("/home//sbx"),
		"home has a newline":        home("/home/sbx\n/x"),
		"workspace is relative":     work("work"),
		"workspace is unclean":      work("/home/sbx/./work"),
		"workspace has a NUL":       work("/home/sbx/wor\x00k"),
		"workspace is empty":        work(""),
	}
}

// TestSSHExecRefusesHostileHosts checks that every unusable or dangerous
// host is refused by Open before any file is written, and that the error
// names neither the user nor the key.
func TestSSHExecRefusesHostileHosts(t *testing.T) {
	before := remoteRunDirs()
	for name, change := range remoteHostileHosts(t) {
		t.Run(name, func(t *testing.T) {
			host, _ := remoteConfigHost(t)
			change(&host)
			runner, err := sshexec.Open(host)
			if err == nil {
				_ = runner.Close()
				t.Fatalf("Open accepted %q", name)
			}
			if !errors.Is(err, sshexec.ErrInvalidHost) {
				t.Fatalf("Open() = %v, want ErrInvalidHost", err)
			}
			if left := remoteNewRunDirs(before); len(left) > 0 {
				t.Fatalf("a run folder was created: %v", left)
			}
			shown := err.Error()
			for _, secret := range []string{remoteGatewayUser, host.User, string(host.PrivateKey), "BEGIN OPENSSH", "-oProxyCommand"} {
				if secret != "" && strings.Contains(shown, secret) {
					t.Fatalf("the error contains %q: %v", secret, err)
				}
			}
		})
	}
}

// remoteSSHSettings runs `ssh -G` on config with the given environment and
// returns the settings it prints, by lower-case name, every value of a name
// joined with a space.
func remoteSSHSettings(t *testing.T, config string, env []string) map[string]string {
	t.Helper()
	ssh, err := exec.LookPath("ssh")
	if err != nil {
		t.Skip("ssh is not installed")
	}
	cmd := exec.Command(ssh, "-G", "-F", config, "remote-sandbox")
	cmd.Env = env
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ssh -G: %v", err)
	}
	settings := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		name, value, _ := strings.Cut(line, " ")
		if name != "" {
			settings[name] = strings.TrimSpace(settings[name] + " " + value)
		}
	}
	return settings
}

// remoteHostileEnvironment makes a home whose ssh configuration would run a
// command and forward everything, and an agent socket that records every
// connection. It returns the environment to put them in and a function
// reporting what they caught.
func remoteHostileEnvironment(t *testing.T) ([]string, func() []string) {
	t.Helper()
	home := remoteMkdir(t)
	marker := filepath.Join(home, "proxy-ran")
	if err := os.Mkdir(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	hostile := "Host *\n  ProxyCommand touch " + marker + "\n  ForwardAgent yes\n  ForwardX11 yes\n  StrictHostKeyChecking no\n  UserKnownHostsFile /dev/null\n  PermitLocalCommand yes\n  LocalCommand touch " + marker + "\n"
	if err := os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte(hostile), 0o600); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(home, "agent.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Skipf("no unix socket: %v", err)
	}
	var connections atomic.Int64
	go func() {
		for {
			c, err := listener.Accept()
			if err != nil {
				return
			}
			connections.Add(1)
			_ = c.Close()
		}
	}()
	t.Cleanup(func() { _ = listener.Close() })
	env := []string{"HOME=" + home, "SSH_AUTH_SOCK=" + socket, "PATH=" + os.Getenv("PATH")}
	return env, func() []string {
		var caught []string
		if _, err := os.Stat(marker); err == nil {
			caught = append(caught, "the home's ssh configuration ran a command")
		}
		if connections.Load() > 0 {
			caught = append(caught, "the agent was used")
		}
		return caught
	}
}

// TestSSHExecWritesAStrictConfiguration checks, with ssh itself, what the
// generated configuration means, and that a hostile home folder and agent
// in the environment change nothing.
func TestSSHExecWritesAStrictConfiguration(t *testing.T) {
	if _, err := exec.LookPath("ssh"); err != nil {
		t.Skip("ssh is not installed")
	}
	host, _ := remoteConfigHost(t)
	before := remoteRunDirs()
	runner, err := sshexec.Open(host)
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	dirs := remoteNewRunDirs(before)
	if len(dirs) != 1 {
		t.Fatalf("run folders = %v", dirs)
	}
	env, caught := remoteHostileEnvironment(t)
	settings := remoteSSHSettings(t, filepath.Join(dirs[0], "config"), env)
	want := map[string]string{
		"hostname": host.Address, "port": "2222", "user": host.User, "stricthostkeychecking": "true",
		"forwardagent": "no", "forwardx11": "no", "identityagent": "none", "batchmode": "yes",
		"userknownhostsfile": filepath.Join(dirs[0], "known_hosts"), "clearallforwardings": "yes",
		"passwordauthentication": "no", "identitiesonly": "yes", "permitlocalcommand": "no",
		"hostkeyalias": "remote-sandbox", "updatehostkeys": "false", "requesttty": "false",
	}
	for name, value := range want {
		if settings[name] != value {
			t.Errorf("ssh -G: %s = %q, want %q", name, settings[name], value)
		}
	}
	for _, name := range []string{"proxycommand", "proxyjump", "localcommand", "controlpath"} {
		if value, ok := settings[name]; ok && value != "none" {
			t.Errorf("ssh -G: %s = %q, want absent or none", name, value)
		}
	}
	if identity := settings["identityfile"]; identity != filepath.Join(dirs[0], "identity") {
		t.Errorf("ssh -G: identityfile = %q", identity)
	}
	if problems := caught(); len(problems) > 0 {
		t.Errorf("ssh -G: %v", problems)
	}
	// The user name reaches ssh exactly: with its token, not as a different one.
	if !strings.Contains(host.User, "#") || settings["user"] != host.User {
		t.Errorf("user = %q", settings["user"])
	}
}

// TestSSHExecIgnoresTheServersOwnSSHSetup checks that a command run while
// the server's home folder has a hostile ssh configuration and its
// environment names an agent neither runs the configuration's commands nor
// uses the agent.
func TestSSHExecIgnoresTheServersOwnSSHSetup(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		env, caught := remoteHostileEnvironment(t)
		for _, entry := range env[:2] {
			name, value, _ := strings.Cut(entry, "=")
			t.Setenv(name, value)
		}
		runner := server.open(t)
		result := remoteRun(t, runner, harnessruntime.RemoteCommandSpec{Binary: "echo", Arguments: []string{"fine"}}, nil)
		if result.exitCode() != 0 || string(result.stdout) != "fine\n" {
			t.Fatalf("run = %v, %q, %q", result.err, result.stdout, result.stderr)
		}
		if problems := caught(); len(problems) > 0 {
			t.Fatalf("%v", problems)
		}
	})
}

// TestRemoteHostNeverPrintsItsSecrets checks that formatting or encoding a
// RemoteHost, a pointer to one, a PreparedProject holding one, or a
// collection of them never shows the user or the private key.
func TestRemoteHostNeverPrintsItsSecrets(t *testing.T) {
	host, _ := remoteConfigHost(t)
	keyLine := strings.Split(string(host.PrivateKey), "\n")[1]
	project := service.PreparedProject{ID: "p", Remote: &host}
	values := map[string]any{
		"host": host, "pointer": &host, "project": project, "project pointer": &project,
		"slice": []service.RemoteHost{host}, "pointer slice": []*service.RemoteHost{&host},
		"map": map[string]service.RemoteHost{"a": host}, "struct": struct{ Host service.RemoteHost }{host},
	}
	for name, value := range values {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q"} {
			shown := fmt.Sprintf(verb, value)
			for _, secret := range []string{host.User, "tok3n", "s3cret", keyLine, "BEGIN OPENSSH"} {
				if strings.Contains(shown, secret) {
					t.Errorf("%s %s shows %q", name, verb, secret)
				}
			}
		}
		for _, encode := range []func(any) ([]byte, error){json.Marshal, func(v any) ([]byte, error) { return json.MarshalIndent(v, "", " ") }} {
			encoded, err := encode(value)
			if err != nil {
				t.Errorf("%s: json: %v", name, err)
				continue
			}
			for _, secret := range []string{host.User, "tok3n", "s3cret", keyLine} {
				if strings.Contains(string(encoded), secret) {
					t.Errorf("%s: json shows %q: %s", name, secret, encoded)
				}
			}
		}
	}
}
