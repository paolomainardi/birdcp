// Package login signs the user in to the NetBird management server and saves
// the list of their own devices.
//
// The sign-in uses the OAuth 2.0 device authorization grant (RFC 8628). The
// access token is used for two read-only API calls and then dropped: it is
// never written to disk, and no refresh token is requested.
package login

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/paolomainardi/birddrop/internal/devices"
	"github.com/paolomainardi/birddrop/internal/netbird"
)

// DefaultClientID is the OAuth client the NetBird CLI uses for device sign-in.
const DefaultClientID = "netbird-cli"

// Options configures a sign-in.
type Options struct {
	// Issuer is the OpenID Connect issuer. Empty means <management URL>/oauth2,
	// the identity provider built into the NetBird management server.
	Issuer string
	// ClientID is the OAuth client ID. Empty means DefaultClientID.
	ClientID string
	// Out receives the sign-in instructions.
	Out io.Writer
	// HTTPClient is used for every request. Nil means a client with a timeout.
	HTTPClient *http.Client
	// Sleep waits between polls. Nil means a timer bound to the context.
	Sleep func(context.Context, time.Duration) error
}

// Run signs the user in and returns a snapshot of their devices.
func Run(ctx context.Context, status *netbird.Status, opts Options) (*devices.Snapshot, error) {
	management, err := httpsURL(status.Management.URL)
	if err != nil {
		return nil, fmt.Errorf("NetBird management URL: %w", err)
	}
	issuer, err := httpsURL(cmp.Or(opts.Issuer, management.JoinPath("oauth2").String()))
	if err != nil {
		return nil, fmt.Errorf("issuer: %w", err)
	}
	local, err := status.LocalAddr()
	if err != nil {
		return nil, err
	}
	c := &client{http: &http.Client{Timeout: 30 * time.Second}, sleep: sleep, out: io.Discard}
	if opts.HTTPClient != nil {
		hc := *opts.HTTPClient
		c.http = &hc
	}
	if opts.Sleep != nil {
		c.sleep = opts.Sleep
	}
	if opts.Out != nil {
		c.out = opts.Out
	}
	// Never follow redirects: the token must reach only the hosts checked here.
	c.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	token, err := c.deviceToken(ctx, issuer, cmp.Or(opts.ClientID, DefaultClientID))
	if err != nil {
		return nil, err
	}
	snap, err := c.ownDevices(ctx, management, token)
	if err != nil {
		return nil, err
	}
	if _, ok := snap.ByIP(local); !ok {
		return nil, errors.New("this device does not belong to the signed-in user")
	}
	snap.ManagementURL = status.Management.URL
	snap.CreatedAt = time.Now().UTC()
	return snap, nil
}

type client struct {
	http  *http.Client
	sleep func(context.Context, time.Duration) error
	out   io.Writer
}

type oauthError struct {
	Code        string `json:"error"`
	Description string `json:"error_description"`
}

func (c *client) deviceToken(ctx context.Context, issuer *url.URL, clientID string) (string, error) {
	var meta struct {
		Issuer         string `json:"issuer"`
		DeviceEndpoint string `json:"device_authorization_endpoint"`
		TokenEndpoint  string `json:"token_endpoint"`
	}
	discovery := issuer.JoinPath(".well-known", "openid-configuration")
	if err := c.do(ctx, http.MethodGet, discovery, nil, "", &meta); err != nil {
		return "", fmt.Errorf("sign-in discovery: %w", err)
	}
	if got, err := httpsURL(meta.Issuer); err != nil || canonical(got) != canonical(issuer) {
		return "", fmt.Errorf("sign-in discovery: issuer is %q, want %q", meta.Issuer, issuer)
	}
	if meta.DeviceEndpoint == "" {
		return "", errors.New("this NetBird server does not offer device sign-in")
	}
	deviceURL, err := httpsURL(meta.DeviceEndpoint)
	if err != nil {
		return "", fmt.Errorf("device endpoint: %w", err)
	}
	tokenURL, err := httpsURL(meta.TokenEndpoint)
	if err != nil {
		return "", fmt.Errorf("token endpoint: %w", err)
	}

	var auth struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		CompleteURI     string `json:"verification_uri_complete"`
		ExpiresIn       int    `json:"expires_in"`
		Interval        int    `json:"interval"`
	}
	form := url.Values{"client_id": {clientID}, "scope": {"openid email"}}
	if err := c.do(ctx, http.MethodPost, deviceURL, form, "", &auth); err != nil {
		return "", fmt.Errorf("device sign-in: %w", err)
	}
	if auth.DeviceCode == "" || auth.ExpiresIn <= 0 {
		return "", errors.New("device sign-in: invalid response")
	}
	link := cmp.Or(auth.CompleteURI, auth.VerificationURI)
	// The complete link carries the user code in its query.
	page, _, _ := strings.Cut(link, "?")
	if _, err := httpsURL(page); err != nil || strings.ContainsFunc(link+auth.UserCode, isControl) {
		return "", errors.New("device sign-in: invalid verification link or code")
	}
	fmt.Fprintf(c.out, "Open this link in a browser and sign in:\n\n  %s\n\n", link)
	if auth.CompleteURI == "" {
		fmt.Fprintf(c.out, "Enter the code: %s\n\n", auth.UserCode)
	}
	fmt.Fprintln(c.out, "Waiting for the sign-in...")

	ctx, cancel := context.WithTimeoutCause(ctx, time.Duration(auth.ExpiresIn)*time.Second,
		errors.New("the sign-in link expired: run `birddrop login` again"))
	defer cancel()
	interval := time.Duration(max(auth.Interval, 5)) * time.Second
	poll := url.Values{
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		"device_code": {auth.DeviceCode},
		"client_id":   {clientID},
	}
	for {
		if err := c.sleep(ctx, interval); err != nil {
			return "", cmp.Or(context.Cause(ctx), err)
		}
		var tok struct {
			AccessToken string `json:"access_token"`
		}
		err := c.do(ctx, http.MethodPost, tokenURL, poll, "", &tok)
		if err == nil {
			if tok.AccessToken == "" {
				return "", errors.New("sign-in returned no access token")
			}
			return tok.AccessToken, nil
		}
		oe, ok := errors.AsType[*oauthError](err)
		switch {
		case ok && oe.Code == "authorization_pending":
		case ok && oe.Code == "slow_down":
			interval += 5 * time.Second
		case ok && oe.Code == "access_denied":
			return "", errors.New("the sign-in was denied")
		case ok && oe.Code == "expired_token":
			return "", errors.New("the sign-in link expired: run `birddrop login` again")
		default:
			return "", fmt.Errorf("sign-in: %w", err)
		}
	}
}

func (c *client) ownDevices(ctx context.Context, management *url.URL, token string) (*devices.Snapshot, error) {
	var user struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	if err := c.do(ctx, http.MethodGet, management.JoinPath("api", "users", "current"), nil, token, &user); err != nil {
		return nil, fmt.Errorf("NetBird current user: %w", err)
	}
	if user.ID == "" {
		return nil, errors.New("NetBird current user: missing ID")
	}
	var peers []struct {
		Name   string `json:"dns_label"`
		IP     string `json:"ip"`
		UserID string `json:"user_id"`
		OS     string `json:"os"`
	}
	if err := c.do(ctx, http.MethodGet, management.JoinPath("api", "peers"), nil, token, &peers); err != nil {
		return nil, fmt.Errorf("NetBird peers: %w", err)
	}
	snap := &devices.Snapshot{Owner: user.Email, UserID: user.ID}
	for _, p := range peers {
		if p.UserID != user.ID {
			continue
		}
		addr, err := netip.ParseAddr(p.IP)
		// The API calls it a label but returns the full DNS name.
		name := netbird.Label(p.Name)
		if err != nil || name == "" || strings.ContainsFunc(name, isControl) {
			continue
		}
		snap.Devices = append(snap.Devices, devices.Device{
			Name: name, IP: addr.Unmap(), OS: strings.TrimSpace(p.OS),
		})
	}
	slices.SortFunc(snap.Devices, func(a, b devices.Device) int { return cmp.Compare(a.Name, b.Name) })
	return snap, nil
}

// do sends a request and decodes a JSON response. A form body makes it a
// POST with a form; a token adds a bearer Authorization header.
func (c *client) do(ctx context.Context, method string, u *url.URL, form url.Values, token string, out any) error {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		var oe oauthError
		if json.Unmarshal(data, &oe) == nil && oe.Code != "" {
			return &oe
		}
		return fmt.Errorf("%s %s: HTTP %d", method, u.Redacted(), resp.StatusCode)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%s %s: invalid response: %w", method, u.Redacted(), err)
	}
	return nil
}

func (e *oauthError) Error() string {
	return strings.TrimSpace(e.Code + " " + e.Description)
}

func httpsURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("%q is not an HTTPS URL", raw)
	}
	return u, nil
}

// canonical makes equal URLs compare equal: NetBird reports its management URL
// with the default port, identity providers usually leave it out.
func canonical(u *url.URL) string {
	host := strings.TrimSuffix(strings.ToLower(u.Host), ":443")
	return host + strings.TrimSuffix(u.EscapedPath(), "/")
}

func isControl(r rune) bool { return r < 0x20 || r == 0x7f }

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return context.Cause(ctx)
	case <-t.C:
		return nil
	}
}
