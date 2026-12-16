package daytonaapi

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// routing sends the SDK's requests to the connection's address and to
// nowhere else. The SDK talks to Daytona Cloud unless an environment
// variable says otherwise, and has no option for another address, so a
// request for the SDK's default host is rewritten to the connection's host,
// and a request for any other host is refused before it leaves the
// process. The key therefore only ever goes to the configured host, whatever
// the environment says.
type routing struct {
	base   http.RoundTripper
	target *url.URL
	sdk    *url.URL
}

// newRouting returns a transport that sends the SDK's default-host requests
// to target through base.
func newRouting(base http.RoundTripper, target, sdk *url.URL) *routing {
	return &routing{base: base, target: target, sdk: sdk}
}

// RoundTrip rewrites a request for the SDK's default host to the connection's
// address, and refuses any other destination.
func (r *routing) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL == nil || !strings.EqualFold(request.URL.Scheme, r.sdk.Scheme) ||
		!strings.EqualFold(request.URL.Host, r.sdk.Host) {
		closeBody(request)
		return nil, errors.New("request to an unexpected destination refused")
	}
	rewritten := request.Clone(request.Context())
	rewritten.URL.Scheme = r.target.Scheme
	rewritten.URL.Host = r.target.Host
	rewritten.URL.Path = strings.TrimRight(r.target.Path, "/") + request.URL.Path
	if request.URL.RawPath != "" {
		rewritten.URL.RawPath = strings.TrimRight(r.target.EscapedPath(), "/") + request.URL.RawPath
	}
	rewritten.Host = r.target.Host
	return r.base.RoundTrip(rewritten)
}

// closeBody closes a request body that a refused request will never send.
func closeBody(request *http.Request) {
	if request.Body != nil {
		_ = request.Body.Close()
	}
}
