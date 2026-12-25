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

// Progress is told how much of a stage is done. It may be nil.
type Progress func(stage string, done, total int64)

// Sent describes a delivered file.
type Sent struct {
	// Name is the name the receiver stored the file under.
	Name string
	// Dir is the receiver's inbox. Older receivers do not report it.
	Dir  string
	Size int64
}

// File sends one file.
func (c *Client) File(ctx context.Context, path string, progress Progress) (Sent, error) {
	f, err := os.Open(path)
	if err != nil {
		// The caller names the file, so keep only the reason.
		if pe, ok := errors.AsType[*os.PathError](err); ok {
			return Sent{}, pe.Err
		}
		return Sent{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Sent{}, err
	}
	if info.IsDir() {
		return Sent{}, errors.New("is a directory: make an archive of it first")
	}
	if !info.Mode().IsRegular() {
		return Sent{}, errors.New("is not a regular file")
	}
	if progress == nil {
		progress = func(string, int64, int64) {}
	}
	h := sha256.New()
	size, err := io.Copy(h, &meter{r: f, stage: "Reading", total: info.Size(), progress: progress, ctx: ctx})
	if err != nil {
		return Sent{}, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return Sent{}, err
	}

	// http.NoBody keeps "Content-Length: 0" for an empty file.
	var body io.Reader = http.NoBody
	if size > 0 {
		body = &meter{r: io.LimitReader(f, size), stage: "Sending", total: size, progress: progress, ctx: ctx}
	}
	target := c.base + "/v1/files/" + url.PathEscape(filepath.Base(path))
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target, body)
	if err != nil {
		return Sent{}, err
	}
	req.ContentLength = size
	req.Header.Set("Content-Digest", receive.FormatDigest(h.Sum(nil)))
	// Wait for the receiver's answer before sending the content, so a refused
	// file is never transmitted.
	req.Header.Set("Expect", "100-continue")

	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, syscall.ECONNREFUSED) {
			return Sent{}, errors.New("birddrop is not running on the other device: run `birddrop service install` there")
		}
		if oe, ok := errors.AsType[*net.OpError](err); ok && oe.Op == "dial" && oe.Timeout() {
			return Sent{}, errors.New("the other device does not answer: check that it is on, and that a NetBird access policy allows the birddrop port")
		}
		return Sent{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return Sent{}, err
	}
	switch resp.StatusCode {
	case http.StatusCreated:
	case http.StatusForbidden:
		return Sent{}, errors.New("the other device does not know this one: run `birddrop login` there")
	default:
		return Sent{}, fmt.Errorf("the other device answered %q", strings.TrimSpace(string(data)))
	}
	var reply receive.Reply
	if err := json.Unmarshal(data, &reply); err != nil {
		return Sent{}, fmt.Errorf("unexpected answer from the other device: %w", err)
	}
	return Sent{Name: reply.Name, Dir: reply.Dir, Size: size}, nil
}

// meter reports what is read through it, and stops when ctx is done.
type meter struct {
	r           io.Reader
	stage       string
	done, total int64
	progress    Progress
	ctx         context.Context //nolint:containedctx // lives as long as one transfer
}

func (m *meter) Read(p []byte) (int, error) {
	if err := m.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := m.r.Read(p)
	m.done += int64(n)
	m.progress(m.stage, m.done, m.total)
	return n, err
}
