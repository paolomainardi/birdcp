package login

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/paolomainardi/birddrop/internal/netbird"
)

const accessToken = "secret-access-token"

// fakeServer is a NetBird management server with its built-in identity
// provider. tokenReplies are the answers of the token endpoint, in order.
func fakeServer(t *testing.T, tokenReplies ...string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("GET /oauth2/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"issuer":%q,"device_authorization_endpoint":%q,"token_endpoint":%q}`,
			srv.URL+"/oauth2", srv.URL+"/oauth2/device", srv.URL+"/oauth2/token")
	})
	mux.HandleFunc("POST /oauth2/device", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("client_id") != DefaultClientID || strings.Contains(r.FormValue("scope"), "offline_access") {
			http.Error(w, `{"error":"invalid_request"}`, http.StatusBadRequest)
			return
		}
		fmt.Fprintf(w, `{"device_code":"dc","user_code":"ABCD","verification_uri":%q,"verification_uri_complete":%q,"expires_in":600,"interval":5}`,
			srv.URL+"/activate", srv.URL+"/activate?user_code=ABCD")
	})
	calls := 0
	mux.HandleFunc("POST /oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		reply := tokenReplies[min(calls, len(tokenReplies)-1)]
		calls++
		if r.FormValue("device_code") != "dc" {
			reply = `{"error":"invalid_grant"}`
		}
		if strings.Contains(reply, `"error"`) {
			w.WriteHeader(http.StatusBadRequest)
		}
		fmt.Fprint(w, reply)
	})
	api := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer "+accessToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			fmt.Fprint(w, body)
		}
	}
	mux.HandleFunc("GET /api/users/current", api(`{"id":"u1","email":"ada@example.com"}`))
	mux.HandleFunc("GET /api/peers", api(`[
		{"dns_label":"laptop.nb.example","ip":"100.90.1.2","user_id":"u1","os":"Darwin"},
		{"dns_label":"Desktop.nb.example","ip":"100.90.1.3","user_id":"u1","os":"Linux"},
		{"dns_label":"coworker.nb.example","ip":"100.90.1.4","user_id":"u2","os":"Linux"},
		{"dns_label":"server","ip":"100.90.1.5","user_id":"","os":"Linux"}]`))
	return srv
}

func run(t *testing.T, srv *httptest.Server, ip string) (string, []string, []time.Duration, error) {
	t.Helper()
	st := &netbird.Status{IP: ip}
	st.Management.URL = srv.URL
	var out string
	var waits []time.Duration
	snap, err := Run(t.Context(), st, Options{
		Prompt:     func(link, code string) { out = link + code },
		HTTPClient: srv.Client(),
		Sleep: func(_ context.Context, d time.Duration) error {
			waits = append(waits, d)
			return nil
		},
	})
	var names []string
	if snap != nil {
		for _, d := range snap.Devices {
			names = append(names, d.Name)
		}
	}
	return out, names, waits, err
}

const okToken = `{"access_token":"` + accessToken + `"}`

func TestRunSavesOnlyOwnDevices(t *testing.T) {
	srv := fakeServer(t, `{"error":"authorization_pending"}`, `{"error":"slow_down"}`, okToken)
	out, names, waits, err := run(t, srv, "100.90.1.2/16")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names, ","); got != "desktop,laptop" {
		t.Fatalf("devices = %s", got)
	}
	if want := []time.Duration{5 * time.Second, 5 * time.Second, 10 * time.Second}; fmt.Sprint(waits) != fmt.Sprint(want) {
		t.Fatalf("waits = %v, want %v", waits, want)
	}
	if !strings.Contains(out, "/activate?user_code=ABCD") {
		t.Fatalf("instructions missing: %q", out)
	}
	if strings.Contains(out, accessToken) {
		t.Fatal("the token was printed")
	}
}

func TestRunRejectsDeviceOfAnotherUser(t *testing.T) {
	srv := fakeServer(t, okToken)
	if _, _, _, err := run(t, srv, "100.90.1.4/16"); err == nil {
		t.Fatal("a coworker's device was accepted")
	}
}

func TestRunStopsOnDenied(t *testing.T) {
	srv := fakeServer(t, `{"error":"access_denied"}`)
	if _, _, _, err := run(t, srv, "100.90.1.2/16"); err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("err = %v", err)
	}
}

func TestRunNeedsHTTPS(t *testing.T) {
	st := &netbird.Status{IP: "100.90.1.2/16"}
	st.Management.URL = "http://netbird.example"
	if _, err := Run(t.Context(), st, Options{}); err == nil {
		t.Fatal("plain HTTP was accepted")
	}
}

func TestCanonicalIgnoresTheDefaultPort(t *testing.T) {
	for raw, same := range map[string]bool{
		"https://nb.example/oauth2/":     true,
		"https://NB.example:443/oauth2":  true,
		"https://nb.example:8443/oauth2": false,
		"https://nb.example/other":       false,
		"https://evil.example/oauth2":    false,
	} {
		u, err := httpsURL(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := canonical(u) == "nb.example/oauth2"; got != same {
			t.Errorf("%s: same = %v", raw, got)
		}
	}
}
