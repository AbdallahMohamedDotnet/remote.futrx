package tests

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/integration/daytonaapi"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/integration/sshgateway"
	"github.com/futrx-com/remote.futrx.com/pkg/daytonatest"
)

// gatewayEnv is an env whose Daytona names a real SSH server as its gateway.
func gatewayEnv(t *testing.T) (*env, *sshServer) {
	t.Helper()
	gateway := newSSHServer(t, newSigner(t))
	return newEnv(t, withGateway(gateway)), gateway
}

// confirmation is the body that confirms a gateway's key.
func confirmation(gateway *sshServer, fingerprint string) map[string]any {
	return map[string]any{"host": gatewayHost, "port": gateway.port(), "fingerprint": fingerprint}
}

// shownKeys reads the host keys the connection reports.
func shownKeys(t *testing.T, e *env) []daytona.HostKeyInfo {
	t.Helper()
	return connection(t, e).SSHHostKeys
}

// The key a gateway presents is recorded as seen, shown with its
// fingerprint, and never confirmed by Remote itself. The request for
// Daytona's configuration carries no key.
func TestGatewayKeyIsSeenButNeverConfirmedAlone(t *testing.T) {
	e, gateway := gatewayEnv(t)
	keys := shownKeys(t, e)
	want := daytona.HostKeyInfo{Host: gatewayHost, Port: gateway.port(), Fingerprint: gateway.fingerprint(), Status: daytona.HostKeyPending}
	if len(keys) != 1 || keys[0] != want {
		t.Fatalf("keys = %+v, want %+v", keys, want)
	}
	for i := 0; i < 3; i++ {
		e.clock.advance(2 * daytona.HostKeyRefreshWait)
		shownKeys(t, e)
		e.call(admin, http.MethodPost, daytona.ConnectionTestRoute, nil).want(t, 200)
	}
	stored := e.state().HostKeys
	if len(stored) != 1 || stored[0].Confirmed != "" || !strings.HasPrefix(stored[0].Seen, "ssh-ed25519 ") || stored[0].APIURL != e.daytona.URL {
		t.Fatalf("stored = %+v", stored)
	}
	reads := 0
	for _, r := range e.fake.Requests() {
		if r.Path == daytona.ConfigPath {
			reads++
			if r.Authorization != "" || r.Header.Get("Authorization") != "" {
				t.Fatalf("the configuration was read with a key: %q", r.Authorization)
			}
		}
	}
	if reads == 0 {
		t.Fatal("Daytona's configuration was never read")
	}
}

// An administrator confirms the key shown, and the confirmation is recorded
// with the address as its target.
func TestConfirmingTheShownKey(t *testing.T) {
	e, gateway := gatewayEnv(t)
	var confirmed daytona.HostKeyInfo
	e.call(admin, http.MethodPost, daytona.HostKeyConfirmRoute, confirmation(gateway, gateway.fingerprint())).want(t, 200).into(t, &confirmed)
	if confirmed.Status != daytona.HostKeyConfirmed || confirmed.Fingerprint != gateway.fingerprint() || confirmed.Host != gatewayHost || confirmed.Port != gateway.port() {
		t.Fatalf("confirmed = %+v", confirmed)
	}
	stored := e.state().HostKeys[0]
	if stored.Confirmed == "" || stored.Confirmed != stored.Seen || stored.ConfirmedAt != e.clock.now().UnixMilli() {
		t.Fatalf("stored = %+v", stored)
	}
	if keys := shownKeys(t, e); len(keys) != 1 || keys[0].Status != daytona.HostKeyConfirmed || keys[0].PreviousFingerprint != "" {
		t.Fatalf("keys = %+v", keys)
	}
	entries := e.audit.of(coreaudit.ActionDaytonaSSHHostKeyConfirm)
	if len(entries) != 1 || !entries[0].OK || entries[0].Target.Name != net.JoinHostPort(gatewayHost, strconv.Itoa(gateway.port())) || entries[0].Actor.Email != admin {
		t.Fatalf("entries = %+v", entries)
	}
}

// Remote dials only a gateway Daytona named: any other host or port is
// refused before a connection is made.
func TestConfirmingAnotherAddressIsRefusedWithoutDialling(t *testing.T) {
	e, gateway := gatewayEnv(t)
	decoy := newSSHServer(t, newSigner(t))
	before := gateway.seen()
	for name, body := range map[string]map[string]any{
		"other port":   {"host": gatewayHost, "port": decoy.port(), "fingerprint": decoy.fingerprint()},
		"other host":   {"host": "localhost", "port": gateway.port(), "fingerprint": gateway.fingerprint()},
		"no port":      {"host": gatewayHost, "port": 0, "fingerprint": gateway.fingerprint()},
		"empty":        {"host": "", "port": 0, "fingerprint": ""},
		"long host":    {"host": strings.Repeat("h", 400), "port": 22, "fingerprint": "SHA256:x"},
		"control char": {"host": "bad\nhost", "port": 22, "fingerprint": "SHA256:x"},
	} {
		got := e.call(admin, http.MethodPost, daytona.HostKeyConfirmRoute, body)
		if got.status != 404 {
			t.Fatalf("%s: status = %d (%s)", name, got.status, got.body)
		}
	}
	if decoy.seen() != 0 || gateway.seen() != before {
		t.Fatalf("a refused request dialled: decoy %d, gateway %d -> %d", decoy.seen(), before, gateway.seen())
	}
	if e.state().HostKeys[0].Confirmed != "" {
		t.Fatal("a refused request confirmed a key")
	}
	for _, entry := range e.audit.of(coreaudit.ActionDaytonaSSHHostKeyConfirm) {
		if entry.OK || len(entry.Target.Name) > 260 || strings.Contains(entry.Target.Name, "\n") {
			t.Fatalf("entry = %+v", entry)
		}
	}
}

// A fingerprint that is not the key's is refused, and nothing is confirmed.
func TestConfirmingAnotherFingerprintIsRefused(t *testing.T) {
	e, gateway := gatewayEnv(t)
	other := newSigner(t)
	for _, fingerprint := range []string{ssh.FingerprintSHA256(other.PublicKey()), "", "SHA256:", gateway.fingerprint() + " ", strings.TrimPrefix(gateway.fingerprint(), "SHA256:")} {
		got := e.call(admin, http.MethodPost, daytona.HostKeyConfirmRoute, confirmation(gateway, fingerprint)).want(t, 409)
		if !strings.Contains(string(got.body), daytona.ErrHostKeyMismatch.Error()) {
			t.Fatalf("body = %s", got.body)
		}
	}
	if stored := e.state().HostKeys[0]; stored.Confirmed != "" || stored.Status() != daytona.HostKeyPending {
		t.Fatalf("stored = %+v", stored)
	}
	entries := e.audit.of(coreaudit.ActionDaytonaSSHHostKeyConfirm)
	if len(entries) != 5 || entries[0].OK || entries[0].Error != daytona.ErrHostKeyMismatch.Error() {
		t.Fatalf("entries = %+v", entries)
	}
}

// A changed key shows as changed with the key it replaces, blocks until it
// is confirmed again, and the old fingerprint does not confirm the new key.
func TestAChangedKeyNeedsConfirmingAgain(t *testing.T) {
	e, gateway := gatewayEnv(t)
	first := gateway.fingerprint()
	e.call(admin, http.MethodPost, daytona.HostKeyConfirmRoute, confirmation(gateway, first)).want(t, 200)

	gateway.rotate()
	second := gateway.fingerprint()
	e.clock.advance(2 * daytona.HostKeyRefreshWait)
	keys := shownKeys(t, e)
	if len(keys) != 1 || keys[0].Status != daytona.HostKeyChanged || keys[0].Fingerprint != second || keys[0].PreviousFingerprint != first {
		t.Fatalf("keys = %+v, want the new key shown as changed over %s", keys, first)
	}
	if stored := e.state().HostKeys[0]; stored.Confirmed == "" || daytona.Fingerprint(stored.Confirmed) != first {
		t.Fatalf("the confirmed key changed: %+v", stored)
	}
	e.call(admin, http.MethodPost, daytona.HostKeyConfirmRoute, confirmation(gateway, first)).want(t, 409)
	if keys := shownKeys(t, e); keys[0].Status != daytona.HostKeyChanged {
		t.Fatalf("keys = %+v", keys)
	}
	var confirmed daytona.HostKeyInfo
	e.call(admin, http.MethodPost, daytona.HostKeyConfirmRoute, confirmation(gateway, second)).want(t, 200).into(t, &confirmed)
	if confirmed.Status != daytona.HostKeyConfirmed || confirmed.Fingerprint != second || confirmed.PreviousFingerprint != "" {
		t.Fatalf("confirmed = %+v", confirmed)
	}
}

// A key rotated between the view and the confirmation is not confirmed: the
// administrator is told to review it again.
func TestAKeyRotatedBetweenViewAndConfirmIsNotConfirmed(t *testing.T) {
	e, gateway := gatewayEnv(t)
	shown := shownKeys(t, e)[0].Fingerprint
	gateway.rotate()
	got := e.call(admin, http.MethodPost, daytona.HostKeyConfirmRoute, confirmation(gateway, shown)).want(t, 409)
	if !strings.Contains(string(got.body), "review it again") {
		t.Fatalf("body = %s", got.body)
	}
	keys := shownKeys(t, e)
	if len(keys) != 1 || keys[0].Status != daytona.HostKeyPending || keys[0].Fingerprint != gateway.fingerprint() {
		t.Fatalf("keys = %+v, want the new key, pending", keys)
	}
	e.call(admin, http.MethodPost, daytona.HostKeyConfirmRoute, confirmation(gateway, gateway.fingerprint())).want(t, 200)
}

// A plain look at the connection reads the gateway at most once a minute.
func TestLookingAtTheConnectionReadsTheGatewayOncePerMinute(t *testing.T) {
	e, gateway := gatewayEnv(t)
	start := gateway.seen()
	shownKeys(t, e)
	first := gateway.seen()
	if first != start+1 {
		t.Fatalf("the first look made %d connections", first-start)
	}
	for i := 0; i < 5; i++ {
		shownKeys(t, e)
	}
	e.clock.advance(daytona.HostKeyRefreshWait - time.Second)
	shownKeys(t, e)
	if gateway.seen() != first {
		t.Fatalf("looks within a minute made %d connections", gateway.seen()-first)
	}
	e.clock.advance(2 * time.Second)
	shownKeys(t, e)
	if gateway.seen() != first+1 {
		t.Fatalf("a look after a minute made %d connections", gateway.seen()-first)
	}
}

// A gateway that cannot be read never fails the call that asked, and keeps
// what is stored. Confirming fails as unreachable.
func TestAnUnreachableGatewayFailsNothingButTheConfirmation(t *testing.T) {
	e, gateway := gatewayEnv(t)
	e.call(admin, http.MethodPost, daytona.HostKeyConfirmRoute, confirmation(gateway, gateway.fingerprint())).want(t, 200)
	stored := e.state().HostKeys
	gateway.close()
	e.clock.advance(2 * daytona.HostKeyRefreshWait)
	e.call(admin, http.MethodGet, daytona.ConnectionRoute, nil).want(t, 200)
	e.call(admin, http.MethodPost, daytona.ConnectionTestRoute, nil).want(t, 200)
	e.call(admin, http.MethodPut, daytona.ConnectionRoute, map[string]string{"apiUrl": e.daytona.URL, "apiKey": daytonatest.DefaultKey}).want(t, 200)
	if after := e.state().HostKeys; len(after) != 1 || after[0] != stored[0] {
		t.Fatalf("the stored key changed: %+v -> %+v", stored, after)
	}
	if keys := shownKeys(t, e); len(keys) != 1 || keys[0].Status != daytona.HostKeyConfirmed {
		t.Fatalf("keys = %+v", keys)
	}
	got := e.call(admin, http.MethodPost, daytona.HostKeyConfirmRoute, confirmation(gateway, gateway.fingerprint())).want(t, 502)
	if !strings.Contains(string(got.body), daytona.ErrHostUnreachable.Error()) {
		t.Fatalf("body = %s", got.body)
	}
}

// A Daytona that names no gateway has no host keys, and the list is empty,
// not null.
func TestNoGatewayMeansNoHostKeys(t *testing.T) {
	e := newEnv(t)
	got := e.call(admin, http.MethodGet, daytona.ConnectionRoute, nil).want(t, 200)
	if !strings.Contains(string(got.body), `"sshHostKeys":[]`) || !strings.Contains(string(got.body), `"modelKeys":[{"provider":"anthropic","keySet":false},{"provider":"openai","keySet":false}]`) {
		t.Fatalf("body = %s", got.body)
	}
	e.call(admin, http.MethodPost, daytona.HostKeyConfirmRoute, map[string]any{"host": gatewayHost, "port": 22, "fingerprint": "SHA256:x"}).want(t, 404)
	notConfigured := newEnv(t, notConnected)
	got = notConfigured.call(admin, http.MethodGet, daytona.ConnectionRoute, nil).want(t, 200)
	if !strings.Contains(string(got.body), `"sshHostKeys":[]`) {
		t.Fatalf("body = %s", got.body)
	}
	notConfigured.call(admin, http.MethodPost, daytona.HostKeyConfirmRoute, map[string]any{"host": gatewayHost, "port": 22, "fingerprint": "SHA256:x"}).want(t, 503)
}

// A key seen at one Daytona address is not shown for another.
func TestHostKeysBelongToTheirAddress(t *testing.T) {
	e, _ := gatewayEnv(t)
	other := httptest.NewServer(daytonatest.New(daytonatest.Options{Key: "other-address-key-1"}))
	t.Cleanup(other.Close)
	e.call(admin, http.MethodPut, daytona.ConnectionRoute, map[string]string{"apiUrl": other.URL, "apiKey": "other-address-key-1"}).want(t, 200)
	if keys := shownKeys(t, e); len(keys) != 0 {
		t.Fatalf("keys = %+v, want none for an address without a gateway", keys)
	}
	if len(e.state().HostKeys) != 1 {
		t.Fatal("the first address's key was dropped")
	}
}

// The reader returns the key a server presents, asks for the preferred type
// first, and refuses a certificate.
func TestReaderReturnsThePresentedKey(t *testing.T) {
	ed, rsaSigner := newSigner(t), newRSASigner(t)
	server := newSSHServer(t, ed, rsaSigner)
	reader := sshgateway.New()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for prefer, want := range map[string]string{"": "ssh-ed25519", "ssh-rsa": "ssh-rsa", "ssh-ed25519": "ssh-ed25519", "unknown-type": "ssh-ed25519"} {
		key, err := reader.HostKey(ctx, gatewayHost, strconv.Itoa(server.port()), prefer)
		if err != nil || !strings.HasPrefix(key, want+" ") {
			t.Fatalf("prefer %q: key = %.20q, error = %v, want %s", prefer, key, err, want)
		}
		if _, _, _, _, perr := ssh.ParseAuthorizedKey([]byte(key)); perr != nil {
			t.Fatalf("prefer %q: %q is not a public key: %v", prefer, key, perr)
		}
	}
	key, _ := reader.HostKey(ctx, gatewayHost, strconv.Itoa(server.port()), "")
	if daytona.Fingerprint(key) != server.fingerprint() {
		t.Fatalf("fingerprint = %s, want %s", daytona.Fingerprint(key), server.fingerprint())
	}

	authority := newSigner(t)
	host := newSigner(t)
	certificate := &ssh.Certificate{Key: host.PublicKey(), CertType: ssh.HostCert, ValidBefore: ssh.CertTimeInfinity, ValidPrincipals: []string{gatewayHost}}
	if err := certificate.SignCert(rand.Reader, authority); err != nil {
		t.Fatal(err)
	}
	certified, err := ssh.NewCertSigner(certificate, host)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reader.HostKey(ctx, gatewayHost, strconv.Itoa(newSSHServer(t, certified).port()), ""); !errors.Is(err, daytona.ErrHostUnreachable) {
		t.Fatalf("a certificate was accepted: %v", err)
	}
}

// The reader fails with one sentinel and no detail, and ctx bounds it.
func TestReaderFailuresAreBoundedAndPlain(t *testing.T) {
	reader := sshgateway.New()
	silent := newSSHServer(t, newSigner(t))
	silent.goSilent()
	started := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_, err := reader.HostKey(ctx, gatewayHost, strconv.Itoa(silent.port()), "")
	if !errors.Is(err, daytona.ErrHostUnreachable) || time.Since(started) > 3*time.Second {
		t.Fatalf("a silent server: %v after %v", err, time.Since(started))
	}
	closed := newSSHServer(t, newSigner(t))
	port := strconv.Itoa(closed.port())
	closed.close()
	for name, call := range map[string]func() error{
		"closed port": func() error { _, err := reader.HostKey(context.Background(), gatewayHost, port, ""); return err },
		"bad port":    func() error { _, err := reader.HostKey(context.Background(), gatewayHost, "x", ""); return err },
		"port zero":   func() error { _, err := reader.HostKey(context.Background(), gatewayHost, "0", ""); return err },
		"no host":     func() error { _, err := reader.HostKey(context.Background(), "", port, ""); return err },
	} {
		err := call()
		if err != daytona.ErrHostUnreachable {
			t.Fatalf("%s: error = %#v, want the sentinel alone", name, err)
		}
	}
}

// The adapter reads the gateway from Daytona's public configuration, without
// the key and without following a redirect.
func TestAdapterReadsTheGatewayWithoutTheKey(t *testing.T) {
	client := daytonaapi.New()
	ctx := context.Background()
	fake := daytonatest.New(daytonatest.Options{SSHHost: "gateway.example.test", SSHPort: 2222})
	host, port, err := client.SSHGateway(ctx, adapterConn(newServer(t, fake), daytonatest.DefaultKey))
	if err != nil || host != "gateway.example.test" || port != 2222 {
		t.Fatalf("gateway = %q %d, %v", host, port, err)
	}
	for _, r := range fake.Requests() {
		if r.Path != daytona.ConfigPath || r.Method != http.MethodGet || r.Header.Get("Authorization") != "" {
			t.Fatalf("request = %+v", r)
		}
	}
	none := daytonatest.New(daytonatest.Options{})
	if host, port, err := client.SSHGateway(ctx, adapterConn(newServer(t, none), daytonatest.DefaultKey)); err != nil || host != "" || port != 0 {
		t.Fatalf("an address without a gateway: %q %d, %v", host, port, err)
	}

	var reached atomic.Int64
	target := newServer(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Add(1) }))
	redirect := newServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/config", http.StatusFound)
	}))
	if _, _, err := client.SSHGateway(ctx, adapterConn(redirect, daytonatest.DefaultKey)); !errors.Is(err, daytona.ErrRemoteUnavailable) || reached.Load() != 0 {
		t.Fatalf("a redirect: error %v, target reached %d times", err, reached.Load())
	}
	failing := newServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) }))
	if _, _, err := client.SSHGateway(ctx, adapterConn(failing, daytonatest.DefaultKey)); !errors.Is(err, daytona.ErrRemoteRateLimit) {
		t.Fatalf("a refusal: %v", err)
	}
	garbage := newServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("not json")) }))
	if _, _, err := client.SSHGateway(ctx, adapterConn(garbage, daytonatest.DefaultKey)); err == nil {
		t.Fatal("an answer that is not JSON was accepted")
	}
}

// The status of a host key follows what is confirmed and what is seen, and
// its fingerprint is the one an administrator is asked to confirm.
func TestHostKeyStatusAndFingerprint(t *testing.T) {
	one, two := newSigner(t), newSigner(t)
	keyOf := func(signer ssh.Signer) string {
		return signer.PublicKey().Type() + " " + base64.StdEncoding.EncodeToString(signer.PublicKey().Marshal())
	}
	cases := []struct {
		name        string
		key         daytona.HostKey
		status      string
		fingerprint string
		previous    string
	}{
		{"nothing seen", daytona.HostKey{}, daytona.HostKeyPending, "", ""},
		{"seen only", daytona.HostKey{Seen: keyOf(one)}, daytona.HostKeyPending, ssh.FingerprintSHA256(one.PublicKey()), ""},
		{"confirmed", daytona.HostKey{Confirmed: keyOf(one), Seen: keyOf(one)}, daytona.HostKeyConfirmed, ssh.FingerprintSHA256(one.PublicKey()), ""},
		{"confirmed, never seen", daytona.HostKey{Confirmed: keyOf(one)}, daytona.HostKeyConfirmed, ssh.FingerprintSHA256(one.PublicKey()), ""},
		{"changed", daytona.HostKey{Confirmed: keyOf(one), Seen: keyOf(two)}, daytona.HostKeyChanged, ssh.FingerprintSHA256(two.PublicKey()), ssh.FingerprintSHA256(one.PublicKey())},
		{"garbage", daytona.HostKey{Seen: "ssh-ed25519 !!!"}, daytona.HostKeyPending, "", ""},
	}
	for _, c := range cases {
		info := c.key.Info()
		if c.key.Status() != c.status || info.Status != c.status || info.Fingerprint != c.fingerprint || info.PreviousFingerprint != c.previous {
			t.Errorf("%s: info = %+v, want %s %q %q", c.name, info, c.status, c.fingerprint, c.previous)
		}
	}
	raw, _ := json.Marshal(daytona.HostKeyInfo{Host: "h", Port: 1, Fingerprint: "SHA256:x", Status: "pending"})
	if string(raw) != `{"host":"h","port":1,"fingerprint":"SHA256:x","status":"pending"}` {
		t.Fatalf("json = %s", raw)
	}
}
