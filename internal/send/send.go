// Package send delivers files to one of the user's own devices.
package send

import (
	"context"
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/paolomainardi/birddrop/internal/receive"
)

// Client sends files to one receiver.
type Client struct {
	base string
	http *http.Client
}

// New returns a client for the receiver at addr.
func New(addr netip.AddrPort) *Client {
	return &Client{
		base: "http://" + addr.String(),
		http: &http.Client{
			// No proxy and no redirect: files go to this address only.
			Transport: &http.Transport{
				DialContext:           (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
				ExpectContinueTimeout: 30 * time.Second,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// File sends one file and returns the name the receiver stored it under.
func (c *Client) File(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", path)
	}
	h := sha256.New()
	size, err := io.Copy(h, f)
	if err != nil {
		return "", err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}

	// http.NoBody keeps "Content-Length: 0" for an empty file.
	var body io.Reader = http.NoBody
	if size > 0 {
		body = io.LimitReader(f, size)
	}
	target := c.base + "/v1/files/" + url.PathEscape(filepath.Base(path))
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target, body)
	if err != nil {
		return "", err
	}
	req.ContentLength = size
	req.Header.Set("Content-Digest", receive.FormatDigest(h.Sum(nil)))
	// Wait for the receiver's answer before sending the content, so a refused
	// file is never transmitted.
	req.Header.Set("Expect", "100-continue")

	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, syscall.ECONNREFUSED) {
			return "", errors.New("birddrop is not running on the other device: run `birddrop service install` there")
		}
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("refused by the other device: %q (HTTP %d)", strings.TrimSpace(string(data)), resp.StatusCode)
	}
	var reply receive.Reply
	if err := json.Unmarshal(data, &reply); err != nil {
		return "", fmt.Errorf("unexpected answer from the other device: %w", err)
	}
	return reply.Name, nil
}
