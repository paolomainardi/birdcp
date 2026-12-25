// Command birddrop sends files between a user's own NetBird devices.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/paolomainardi/birddrop/internal/devices"
	"github.com/paolomainardi/birddrop/internal/inbox"
	"github.com/paolomainardi/birddrop/internal/login"
	"github.com/paolomainardi/birddrop/internal/netbird"
	"github.com/paolomainardi/birddrop/internal/notify"
	"github.com/paolomainardi/birddrop/internal/receive"
	"github.com/paolomainardi/birddrop/internal/send"
	"github.com/paolomainardi/birddrop/internal/service"
)

// version is set by the release build.
var version = ""

const usage = `birddrop sends files between your own NetBird devices.

Usage:
  birddrop login                       sign in and save the list of your devices
  birddrop devices                     list your devices
  birddrop send <device> <file>...     send files to one of your devices
  birddrop receive                     receive files until stopped
  birddrop service install|uninstall   receive files in the background
  birddrop version                     print the version

Run "birddrop <command> -h" for the options of a command.
`

// errUsage means the message was already printed.
var errUsage = errors.New("usage")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
	case errors.Is(err, errUsage):
		os.Exit(2)
	default:
		fmt.Fprintln(os.Stderr, "birddrop:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return errUsage
	}
	name, args := args[0], args[1:]
	switch name {
	case "login":
		return runLogin(ctx, args, stdout, stderr)
	case "devices":
		return runDevices(ctx, args, stdout, stderr)
	case "send":
		return runSend(ctx, args, stdout, stderr)
	case "receive":
		return runReceive(ctx, args, stderr)
	case "service":
		return runService(ctx, args, stdout, stderr)
	case "version", "-version", "--version":
		fmt.Fprintln(stdout, "birddrop", buildVersion())
		return nil
	case "help", "-h", "-help", "--help":
		fmt.Fprint(stdout, usage)
		return nil
	}
	fmt.Fprintf(stderr, "birddrop: unknown command %q\n\n%s", name, usage)
	return errUsage
}

func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "dev"
}

// newFlags returns a flag set whose help shows how to call the command.
func newFlags(synopsis string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("birddrop", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: birddrop %s\n", synopsis)
		fs.PrintDefaults()
	}
	return fs
}

// parse reads the flags and checks the number of arguments. A negative
// maximum means no limit.
func parse(fs *flag.FlagSet, args []string, minArgs, maxArgs int) error {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return errUsage
	}
	if fs.NArg() < minArgs || (maxArgs >= 0 && fs.NArg() > maxArgs) {
		fs.Usage()
		return errUsage
	}
	return nil
}

func portFlag(fs *flag.FlagSet) *uint16 {
	port := new(uint16(receive.DefaultPort))
	fs.Func("port", fmt.Sprintf("TCP port of the receiver (default %d)", receive.DefaultPort), func(s string) error {
		n, err := strconv.ParseUint(s, 10, 16)
		if err != nil || n == 0 {
			return errors.New("want a number from 1 to 65535")
		}
		*port = uint16(n)
		return nil
	})
	return port
}

func runLogin(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("login [options]", stderr)
	issuer := fs.String("issuer", "", "OpenID Connect issuer (default: the one built into your NetBird server)")
	clientID := fs.String("client-id", login.DefaultClientID, "OAuth client ID with device sign-in enabled")
	if err := parse(fs, args, 0, 0); err != nil {
		return err
	}
	path, err := devices.DefaultPath()
	if err != nil {
		return err
	}
	st, err := netbird.Read(ctx)
	if err != nil {
		return err
	}
	snap, err := login.Run(ctx, st, login.Options{Issuer: *issuer, ClientID: *clientID, Out: stdout})
	if err != nil {
		return err
	}
	if err := snap.Save(path); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "\nSigned in as %s. Saved %d of your devices:\n\n", snap.Owner, len(snap.Devices))
	return printDevices(stdout, snap, st)
}

func runDevices(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if err := parse(newFlags("devices", stderr), args, 0, 0); err != nil {
		return err
	}
	snap, st, err := state(ctx)
	if err != nil {
		return err
	}
	return printDevices(stdout, snap, st)
}

func printDevices(w io.Writer, snap *devices.Snapshot, st *netbird.Status) error {
	local, err := st.LocalAddr()
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)
	fmt.Fprintln(tw, "NAME\tADDRESS\tSTATUS")
	for _, d := range snap.Devices {
		status := "not reachable"
		if d.IP == local {
			status = "this device"
		} else if p, ok := st.Peer(d.IP); ok && snap.Verify(st, d) == nil {
			// An idle peer connects on demand, so it is not "offline".
			status = strings.ToLower(p.Status)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", d.Name, d.IP, status)
	}
	return tw.Flush()
}

func runSend(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("send [options] <device> <file>...", stderr)
	port := portFlag(fs)
	if err := parse(fs, args, 2, -1); err != nil {
		return err
	}
	snap, st, err := state(ctx)
	if err != nil {
		return err
	}
	d, ok := snap.ByName(fs.Arg(0))
	if !ok {
		return fmt.Errorf("%q is not one of your devices: see `birddrop devices`, or run `birddrop login` if it is new", fs.Arg(0))
	}
	if local, err := st.LocalAddr(); err == nil && d.IP == local {
		return fmt.Errorf("%s is this device", d.Name)
	}
	if err := snap.Verify(st, d); err != nil {
		return err
	}
	client := send.New(netip.AddrPortFrom(d.IP, *port))
	var errs []error
	for _, path := range fs.Args()[1:] {
		saved, err := client.File(ctx, path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			if ctx.Err() != nil {
				break
			}
			continue
		}
		if saved == filepath.Base(path) {
			fmt.Fprintf(stdout, "Sent %s to %s\n", path, d.Name)
		} else {
			fmt.Fprintf(stdout, "Sent %s to %s as %q\n", path, d.Name, saved)
		}
	}
	return errors.Join(errs...)
}

type receiveOptions struct {
	port     *uint16
	inbox    *string
	maxSize  *int64
	noNotify *bool
}

func receiveFlags(fs *flag.FlagSet) (receiveOptions, error) {
	dir, err := inbox.DefaultDir()
	if err != nil {
		return receiveOptions{}, err
	}
	return receiveOptions{
		port:     portFlag(fs),
		inbox:    fs.String("inbox", dir, "directory for received files"),
		maxSize:  fs.Int64("max-size", 0, "largest accepted file in bytes, 0 for no limit"),
		noNotify: fs.Bool("no-notify", false, "do not show desktop notifications"),
	}, nil
}

func runReceive(ctx context.Context, args []string, stderr io.Writer) error {
	fs := newFlags("receive [options]", stderr)
	opts, err := receiveFlags(fs)
	if err != nil {
		return err
	}
	if err := parse(fs, args, 0, 0); err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(stderr, nil))
	in, err := inbox.Open(*opts.inbox)
	if err != nil {
		return err
	}
	defer in.Close()
	srv := &receive.Server{Inbox: in, Log: log, MaxSize: *opts.maxSize, Authorize: authorize}
	if !*opts.noNotify {
		srv.Received = func(from devices.Device, name string) {
			go notify.Send(context.WithoutCancel(ctx), "File from "+from.Name, name)
		}
	}
	return serve(ctx, srv, *opts.port, *opts.inbox, log)
}

const retryEvery = 10 * time.Second

// serve listens on the NetBird address only. It follows the address when
// NetBird starts late, reconnects or moves to another network.
func serve(ctx context.Context, srv *receive.Server, port uint16, dir string, log *slog.Logger) error {
	var lastErr string
	for {
		addr, err := localAddr(ctx)
		if err == nil {
			var l net.Listener
			l, err = new(net.ListenConfig).Listen(ctx, "tcp", netip.AddrPortFrom(addr, port).String())
			if err == nil {
				lastErr = ""
				log.Info("ready to receive", "address", l.Addr().String(), "inbox", dir)
				err = serveWhile(ctx, srv, l, addr)
			}
		}
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, syscall.EADDRINUSE) {
			return fmt.Errorf("port %d is in use: is birddrop already running?", port)
		}
		if err != nil && err.Error() != lastErr {
			lastErr = err.Error()
			log.Warn("not receiving, will keep trying", "reason", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(retryEvery):
		}
	}
}

// serveWhile serves until the NetBird address is no longer addr.
func serveWhile(ctx context.Context, srv *receive.Server, l net.Listener, addr netip.Addr) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		for range time.Tick(retryEvery) {
			if ctx.Err() != nil {
				return
			}
			// An error can be temporary: only a different address counts.
			if now, err := localAddr(ctx); err == nil && now != addr {
				cancel()
				return
			}
		}
	}()
	return srv.Serve(ctx, l)
}

func localAddr(ctx context.Context) (netip.Addr, error) {
	st, err := readStatus(ctx)
	if err != nil {
		return netip.Addr{}, err
	}
	return st.LocalAddr()
}

// authorize accepts an address only when it belongs to one of the user's
// devices, both in the saved list and in the live NetBird status.
func authorize(ctx context.Context, addr netip.Addr) (devices.Device, error) {
	path, err := devices.DefaultPath()
	if err != nil {
		return devices.Device{}, err
	}
	// Read on each transfer, so a new `birddrop login` applies at once.
	snap, err := devices.Load(path)
	if err != nil {
		return devices.Device{}, err
	}
	d, ok := snap.ByIP(addr)
	if !ok {
		return devices.Device{}, errors.New("not in your device list: if it is yours, run `birddrop login` on this device")
	}
	st, err := readStatus(ctx)
	if err != nil {
		return devices.Device{}, err
	}
	return d, snap.Verify(st, d)
}

func state(ctx context.Context) (*devices.Snapshot, *netbird.Status, error) {
	path, err := devices.DefaultPath()
	if err != nil {
		return nil, nil, err
	}
	snap, err := devices.Load(path)
	if err != nil {
		return nil, nil, err
	}
	st, err := readStatus(ctx)
	return snap, st, err
}

func readStatus(ctx context.Context) (*netbird.Status, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return netbird.Read(ctx)
}

func runService(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	const synopsis = "service install [options] | uninstall"
	if len(args) == 0 {
		newFlags(synopsis, stderr).Usage()
		return errUsage
	}
	switch args[0] {
	case "install":
		fs := newFlags("service install [options]", stderr)
		opts, err := receiveFlags(fs)
		if err != nil {
			return err
		}
		if err := parse(fs, args[1:], 0, 0); err != nil {
			return err
		}
		dir, err := filepath.Abs(*opts.inbox)
		if err != nil {
			return err
		}
		path, err := service.Install(ctx, []string{
			"receive",
			"-port=" + strconv.Itoa(int(*opts.port)),
			"-inbox=" + dir,
			"-max-size=" + strconv.FormatInt(*opts.maxSize, 10),
			"-no-notify=" + strconv.FormatBool(*opts.noNotify),
		})
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Receiving files in the background into %s\nService file: %s\n", dir, path)
		if devicesPath, err := devices.DefaultPath(); err == nil {
			if _, err := devices.Load(devicesPath); err != nil {
				fmt.Fprintln(stdout, "Nothing is accepted yet:", err)
			}
		}
		return nil
	case "uninstall":
		if err := parse(newFlags("service uninstall", stderr), args[1:], 0, 0); err != nil {
			return err
		}
		if err := service.Uninstall(ctx); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Service removed. Received files are still in your inbox.")
		return nil
	}
	newFlags(synopsis, stderr).Usage()
	return errUsage
}
