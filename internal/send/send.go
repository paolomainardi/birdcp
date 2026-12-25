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

	"github.com/paolomainardi/birdcp/internal/receive"
)

// ErrIsDir means File was given a directory.
var ErrIsDir = errors.New("is a directory: add -r to send it")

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
				DialContext:           dial,
				ResponseHeaderTimeout: 2 * time.Minute,
				ExpectContinueTimeout: 30 * time.Second,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// dial connects with a limit on how long one write can wait, so a receiver
// that stops reading cannot hold the sender forever.
func dial(ctx context.Context, network, addr string) (net.Conn, error) {
	conn, err := (&net.Dialer{Timeout: 15 * time.Second}).DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	return stallConn{conn}, nil
}

type stallConn struct{ net.Conn }

func (c stallConn) Write(p []byte) (int, error) {
	if err := c.SetWriteDeadline(time.Now().Add(time.Minute)); err != nil {
		return 0, err
	}
	return c.Conn.Write(p)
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
	return c.put(ctx, path, filepath.Base(path), progress)
}

// put sends the file at path under the name target, with "/" separators.
func (c *Client) put(ctx context.Context, path, target string, progress Progress) (Sent, error) {
	// Check first: opening a named pipe would wait for a writer.
	info, err := os.Stat(path)
	if err != nil {
		return Sent{}, reason(err)
	}
	if info.IsDir() {
		return Sent{}, ErrIsDir
	}
	if !info.Mode().IsRegular() {
		return Sent{}, errors.New("is not a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return Sent{}, reason(err)
	}
	defer f.Close()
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.base+"/v1/files/"+escape(target), body)
	if err != nil {
		return Sent{}, err
	}
	req.ContentLength = size
	req.Header.Set("Content-Digest", receive.FormatDigest(h.Sum(nil)))
	if size > 1<<20 {
		// Wait for the receiver's answer before sending the content, so a large
		// file that is refused is never transmitted.
		req.Header.Set("Expect", "100-continue")
	}
	reply, err := c.do(req)
	if err != nil {
		return Sent{}, err
	}
	return Sent{Name: reply.Name, Dir: reply.Dir, Size: size}, nil
}

func (c *Client) mkdir(ctx context.Context, target string) (receive.Reply, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/dirs/"+escape(target), http.NoBody)
	if err != nil {
		return receive.Reply{}, err
	}
	return c.do(req)
}

// escape keeps the "/" between names and escapes everything else.
func escape(target string) string {
	parts := strings.Split(target, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func (c *Client) do(req *http.Request) (receive.Reply, error) {
	var reply receive.Reply
	ctx, cancel := context.WithCancel(req.Context())
	defer cancel()
	resp, err := c.http.Do(req.WithContext(ctx))
	if err != nil {
		if errors.Is(err, syscall.ECONNREFUSED) {
			return reply, errors.New("birdcp is not running on the other device: run `birdcp service install` there")
		}
		if oe, ok := errors.AsType[*net.OpError](err); ok && oe.Op == "dial" && oe.Timeout() {
			return reply, errors.New("the other device does not answer: check that it is on, and that a NetBird access policy allows the birdcp port")
		}
		return reply, err
	}
	defer resp.Body.Close()
	// The answer is short: do not wait for a receiver that stops halfway.
	defer time.AfterFunc(30*time.Second, cancel).Stop()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return reply, err
	}
	switch resp.StatusCode {
	case http.StatusCreated:
	case http.StatusForbidden:
		return reply, errors.New("the other device does not know this one: run `birdcp login` there")
	case http.StatusNotFound:
		return reply, errors.New("the other device has an older birdcp: update it there")
	default:
		return reply, fmt.Errorf("the other device answered %q", strings.TrimSpace(string(data)))
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return reply, fmt.Errorf("unexpected answer from the other device: %w", err)
	}
	return reply, nil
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
