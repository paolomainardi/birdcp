// Package devices stores the list of devices that belong to the signed-in user.
//
// The list is a snapshot taken by `birdcp login`. It holds names and
// addresses only, never a credential.
package devices

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/paolomainardi/birdcp/internal/netbird"
)

// Device is one of the user's own devices.
type Device struct {
	Name string     `json:"name"`
	IP   netip.Addr `json:"ip"`
	OS   string     `json:"os,omitempty"`
}

// Snapshot is the saved list of the user's devices on one NetBird network.
type Snapshot struct {
	Owner         string    `json:"owner"`
	UserID        string    `json:"userId"`
	ManagementURL string    `json:"managementUrl"`
	CreatedAt     time.Time `json:"createdAt"`
	Devices       []Device  `json:"devices"`
}

// ErrNoSnapshot means `birdcp login` has not run on this device.
var ErrNoSnapshot = errors.New("no device list yet: run `birdcp login`")

// ErrNoManagement means NetBird cannot learn that a device was removed.
var ErrNoManagement = errors.New("NetBird has lost its management server: run `netbird status` to see why")

// DefaultPath is where the snapshot is stored.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "birdcp", "devices.json"), nil
}

// Load reads a snapshot.
func Load(path string) (*Snapshot, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoSnapshot
	}
	if err != nil {
		return nil, err
	}
	var s Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("%s is damaged, run `birdcp login` again: %w", path, err)
	}
	return &s, nil
}

// Save writes the snapshot atomically, readable only by the current user.
func (s *Snapshot) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(s, json.Deterministic(true))
	if err != nil {
		return err
	}
	return WriteFile(path, data)
}

// WriteFile replaces a file in one step, so a reader never sees half of it.
// Only the current user can read it.
func WriteFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// ByIP returns the device with the given address.
func (s *Snapshot) ByIP(addr netip.Addr) (Device, bool) {
	i := slices.IndexFunc(s.Devices, func(d Device) bool { return d.IP == addr.Unmap() })
	if i < 0 {
		return Device{}, false
	}
	return s.Devices[i], true
}

// Find returns the devices a name or an address can mean: the one with exactly
// that name, or every device whose name contains it. Case is ignored.
func (s *Snapshot) Find(name string) []Device {
	if addr, err := netip.ParseAddr(name); err == nil {
		if d, ok := s.ByIP(addr); ok {
			return []Device{d}
		}
		return nil
	}
	name = strings.ToLower(name)
	var found []Device
	for _, d := range s.Devices {
		if d.Name == name {
			return []Device{d}
		}
		if name != "" && strings.Contains(d.Name, name) {
			found = append(found, d)
		}
	}
	return found
}

// Verify checks that a device from the snapshot is the same device the live
// NetBird status reports at that address, on the same network.
func (s *Snapshot) Verify(st *netbird.Status, d Device) error {
	if !s.SameNetwork(st) {
		return fmt.Errorf("this device is now on another NetBird network (%s): run `birdcp login`", st.Management.URL)
	}
	// Without it, the client does not learn that a device was removed.
	if !st.Management.Connected {
		return ErrNoManagement
	}
	p, ok := st.Peer(d.IP)
	if !ok {
		return fmt.Errorf("%s (%s) is not reachable from this device", d.Name, d.IP)
	}
	if p.Label() != strings.ToLower(d.Name) {
		return fmt.Errorf("%s is now %q in NetBird: run `birdcp login`", d.IP, p.Label())
	}
	return nil
}

// SameNetwork reports whether NetBird is on the network of the snapshot.
func (s *Snapshot) SameNetwork(st *netbird.Status) bool {
	return sameURL(st.Management.URL, s.ManagementURL)
}

func sameURL(a, b string) bool {
	return strings.TrimSuffix(a, "/") == strings.TrimSuffix(b, "/")
}
