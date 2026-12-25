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
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/paolomainardi/birddrop/internal/devices"
	"github.com/paolomainardi/birddrop/internal/inbox"
	"github.com/paolomainardi/birddrop/internal/login"
	"github.com/paolomainardi/birddrop/internal/netbird"
	"github.com/paolomainardi/birddrop/internal/notify"
	"github.com/paolomainardi/birddrop/internal/receive"
	"github.com/paolomainardi/birddrop/internal/send"
	"github.com/paolomainardi/birddrop/internal/service"
	"github.com/paolomainardi/birddrop/internal/ui"
)

// version is set by the release build.
var version = ""

type commandHelp struct{ name, args, text string }

var commandList = []commandHelp{
	{"send", "<device> <file>...", "send files to one of your devices"},
	{"devices", "", "list your devices and which are ready"},
	{"login", "", "sign in and save the list of your devices"},
	{"receive", "", "receive files until stopped"},
	{"service", "install|uninstall", "receive files in the background"},
	{"completion", "bash|fish|zsh", "print the completion script of a shell"},
	{"version", "", "print the version"},
}

func printHelp(w io.Writer) {
	u := ui.New(w)
	u.Line(u.Bold("birddrop"), " sends files between your own NetBird devices.")
	u.Line()
	u.Line(u.Bold("Commands"))
	for _, c := range commandList {
		pad := strings.Repeat(" ", 32-len(c.name)-len(c.args))
		u.Line("  ", u.Accent(c.name), " ", u.Dim(c.args), pad, c.text)
	}
	u.Line()
	u.Line(u.Bold("Start here"), ", on each device")
	u.Line("  birddrop login")
	u.Line("  birddrop service install")
	u.Line()
	u.Line(u.Text("Run `birddrop <command> -h` for the options of a command."))
}

// These errors mean the message was already printed.
var (
	errUsage  = errors.New("usage")
	errFailed = errors.New("failed")
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
	case errors.Is(err, errUsage):
		os.Exit(2)
	case errors.Is(err, errFailed):
		os.Exit(1)
	default:
		printError(ui.New(os.Stderr), err)
		os.Exit(1)
	}
}

// printError shows an error. The text after ": run" or ": see" is the way out,
// so it gets its own line.
func printError(u *ui.UI, err error) {
	text := err.Error()
	for _, sep := range []string{": run ", ": see "} {
		if problem, hint, ok := strings.CutLast(text, sep); ok {
			u.Fail(problem)
			u.Hint(strings.TrimPrefix(sep, ": ") + hint)
			return
		}
	}
	u.Fail(text)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		printHelp(stderr)
		return errUsage
	}
	name, args := args[0], args[1:]
	switch name {
	case "login":
		return runLogin(ctx, args, stdout, stderr)
	case "devices", "peers":
		return runDevices(ctx, args, stdout, stderr)
	case "send":
		return runSend(ctx, args, stdout, stderr)
	case "receive":
		return runReceive(ctx, args, stderr)
	case "service":
		return runService(ctx, args, stdout, stderr)
	case "completion":
		return runCompletion(args, stdout, stderr)
	case "__complete":
		return runComplete(args, stdout)
	case "version", "-version", "--version":
		fmt.Fprintln(stdout, "birddrop", buildVersion())
		return nil
	case "help", "-h", "-help", "--help":
		printHelp(stdout)
		return nil
	}
	printError(ui.New(stderr), fmt.Errorf("unknown command %q: run `birddrop help`", name))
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
	fs.Func("port", fmt.Sprintf("TCP `port` of the receiver (default %d)", receive.DefaultPort), func(s string) error {
		n, err := strconv.ParseUint(s, 10, 16)
		if err != nil || n == 0 {
			return errors.New("want a number from 1 to 65535")
		}
		*port = uint16(n)
		return nil
	})
	return port
}

func loginFlags(fs *flag.FlagSet) (issuer, clientID *string) {
	return fs.String("issuer", "", "OpenID Connect issuer (default: the one built into your NetBird server)"),
		fs.String("client-id", login.DefaultClientID, "OAuth client ID with device sign-in enabled")
}

func runLogin(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("login [options]", stderr)
	issuer, clientID := loginFlags(fs)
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
	u := ui.New(stdout)
	stop := func() {}
	snap, err := login.Run(ctx, st, login.Options{
		Issuer:   *issuer,
		ClientID: *clientID,
		Prompt: func(link, code string) {
			u.Line("Open this link in a browser, on any device:")
			u.Line()
			u.Line("  ", u.Accent(link))
			if code != "" {
				u.Line("  Code: ", u.Bold(code))
			}
			u.Line()
			stop = u.Spin("Waiting for you to sign in")
		},
	})
	stop()
	if err != nil {
		return err
	}
	if err := snap.Save(path); err != nil {
		return err
	}
	u.OK("Signed in as " + u.Bold(ui.Clean(snap.Owner)))
	u.Line()
	return printDevices(ctx, u, snap, st, receive.DefaultPort)
}

func runDevices(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("devices [options]", stderr)
	port := portFlag(fs)
	if err := parse(fs, args, 0, 0); err != nil {
		return err
	}
	snap, st, err := state(ctx)
	if err != nil {
		return err
	}
	return printDevices(ctx, ui.New(stdout), snap, st, *port)
}

func printDevices(ctx context.Context, u *ui.UI, snap *devices.Snapshot, st *netbird.Status, port uint16) error {
	local, err := st.LocalAddr()
	if err != nil {
		return err
	}
	type row struct {
		mark, state string
		dim         bool
	}
	rows := make([]row, len(snap.Devices))
	var wg sync.WaitGroup
	width := 0
	for i, d := range snap.Devices {
		width = max(width, len(d.Name))
		wg.Go(func() {
			peer, ok := st.Peer(d.IP)
			switch {
			case d.IP == local:
				rows[i] = row{mark: u.Accent("●"), state: "this device"}
			case isPhone(d.OS):
				rows[i] = row{mark: u.Dim("○"), state: "phones are not supported yet", dim: true}
			case !ok || snap.Verify(st, d) != nil:
				rows[i] = row{mark: u.Dim("○"), state: "not reachable", dim: true}
			default:
				err := probe(ctx, netip.AddrPortFrom(d.IP, port))
				switch {
				case err == nil:
					rows[i] = row{mark: u.Green("●"), state: u.Green("ready")}
				case errors.Is(err, syscall.ECONNREFUSED):
					rows[i] = row{mark: u.Yellow("●"), state: "online, birddrop is not running"}
				case peer.Connected():
					rows[i] = row{mark: u.Yellow("●"), state: "online, birddrop does not answer"}
				default:
					rows[i] = row{mark: u.Dim("○"), state: "offline", dim: true}
				}
			}
		})
	}
	wg.Wait()
	for i, d := range snap.Devices {
		name := ui.Pad(d.Name, width)
		if rows[i].dim {
			u.Line(rows[i].mark, " ", u.Dim(name+"  "+rows[i].state))
		} else {
			u.Line(rows[i].mark, " ", u.Bold(name), "  ", rows[i].state)
		}
	}
	return nil
}

// isPhone reads the OS as NetBird writes it, for example "iOS 18.1".
func isPhone(system string) bool {
	system = strings.ToLower(system)
	return strings.HasPrefix(system, "ios") || strings.HasPrefix(system, "ipados") || strings.HasPrefix(system, "android")
}

// probe opens and closes a connection to see whether a receiver is there.
func probe(ctx context.Context, addr netip.AddrPort) error {
	conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "tcp", addr.String())
	if err != nil {
		return err
	}
	return conn.Close()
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
	found := snap.Find(fs.Arg(0))
	switch len(found) {
	case 0:
		return fmt.Errorf("none of your devices is %q: run `birddrop devices` to list them, or `birddrop login` if it is new", fs.Arg(0))
	case 1:
	default:
		names := make([]string, len(found))
		for i, d := range found {
			names[i] = d.Name
		}
		return fmt.Errorf("%q matches %d devices: %s", fs.Arg(0), len(names), strings.Join(names, ", "))
	}
	d := found[0]
	if local, err := st.LocalAddr(); err == nil && d.IP == local {
		return fmt.Errorf("%s is this device", d.Name)
	}
	if err := snap.Verify(st, d); err != nil {
		return err
	}
	client := send.New(netip.AddrPortFrom(d.IP, *port))
	return sendAll(ctx, client, d.Name, fs.Args()[1:], ui.New(stdout), ui.New(stderr))
}

const maxNameWidth = 40

func sendAll(ctx context.Context, client *send.Client, device string, paths []string, out, errOut *ui.UI) error {
	width := 0
	for _, path := range paths {
		width = min(max(width, utf8.RuneCountInString(filepath.Base(path))), maxNameWidth)
	}
	out.Line(out.Dim("To "), out.Bold(device))
	failed, dir := false, ""
	for _, path := range paths {
		name := ui.Pad(ui.Clean(filepath.Base(path)), width)
		bar := errOut.Bar(name)
		start := time.Now()
		sent, err := client.File(ctx, path, bar.Update)
		bar.Clear()
		if ctx.Err() != nil {
			return errors.New("stopped, the last file was not sent")
		}
		if err != nil {
			failed = true
			printError(errOut, fmt.Errorf("%s  %w", name, err))
			continue
		}
		dir = sent.Dir
		detail := fmt.Sprintf("  %9s", ui.Size(sent.Size))
		if took := time.Since(start); took > time.Second {
			detail += "  in " + took.Round(time.Second).String()
		}
		if sent.Name != filepath.Base(path) {
			detail += "  saved as " + ui.Clean(sent.Name)
		}
		out.OK(name + out.Dim(detail))
	}
	if dir != "" {
		out.Line(out.Dim("In "), ui.Clean(dir))
	}
	if failed {
		return errFailed
	}
	return nil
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
		inbox:    fs.String("inbox", dir, "`directory` for received files"),
		maxSize:  fs.Int64("max-size", 0, "largest accepted file in `bytes`, 0 for no limit"),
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
	if u := ui.New(stderr); u.Live {
		log = slog.New(prettyHandler{u})
	}
	in, err := inbox.Open(*opts.inbox)
	if err != nil {
		return err
	}
	defer in.Close()
	srv := &receive.Server{Inbox: in, Dir: shortDir(*opts.inbox), Log: log, MaxSize: *opts.maxSize, Authorize: authorize}
	if !*opts.noNotify {
		srv.Received = func(from devices.Device, name string) {
			go notify.Send(context.WithoutCancel(ctx), "File from "+from.Name, name)
		}
	}
	return serve(ctx, srv, *opts.port, *opts.inbox, log)
}

// shortDir writes the home directory as "~".
func shortDir(dir string) string {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return dir
	}
	if rest, ok := strings.CutPrefix(dir, home); ok && (rest == "" || rest[0] == filepath.Separator) {
		return "~" + rest
	}
	return dir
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
		u := ui.New(stdout)
		u.OK("Receiving in the background")
		u.Line(u.Dim("  Files     "), dir)
		u.Line(u.Dim("  Service   "), path)
		if devicesPath, err := devices.DefaultPath(); err == nil {
			if _, err := devices.Load(devicesPath); err != nil {
				u.Warn("Files are refused until you sign in")
				u.Hint("run `birddrop login`")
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
		ui.New(stdout).OK("Service removed. The files you received are still there.")
		return nil
	}
	newFlags(synopsis, stderr).Usage()
	return errUsage
}
