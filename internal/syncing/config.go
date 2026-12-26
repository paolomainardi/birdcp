package syncing

import (
	"encoding/xml"
	"net/netip"
	"path/filepath"

	"github.com/paolomainardi/birdcp/internal/devices"
)

// DefaultPort is the TCP port of birdcp's own Syncthing. It is not Syncthing's
// usual one, so both can run on a device.
const DefaultPort = 44145

type configXML struct {
	XMLName xml.Name    `xml:"configuration"`
	Version int         `xml:"version,attr"`
	Folders []folderXML `xml:"folder"`
	Devices []deviceXML `xml:"device"`
	GUI     guiXML      `xml:"gui"`
	Options optionsXML  `xml:"options"`
}

type folderXML struct {
	ID         string        `xml:"id,attr"`
	Label      string        `xml:"label,attr"`
	Path       string        `xml:"path,attr"`
	Type       string        `xml:"type,attr"`
	Watch      bool          `xml:"fsWatcherEnabled,attr"`
	WatchDelay int           `xml:"fsWatcherDelayS,attr"`
	Rescan     int           `xml:"rescanIntervalS,attr"`
	Devices    []idXML       `xml:"device"`
	Versioning versioningXML `xml:"versioning"`
}

type idXML struct {
	ID string `xml:"id,attr"`
}

type versioningXML struct {
	Type   string     `xml:"type,attr"`
	Params []paramXML `xml:"param"`
}

type paramXML struct {
	Key string `xml:"key,attr"`
	Val string `xml:"val,attr"`
}

type deviceXML struct {
	ID      string `xml:"id,attr"`
	Name    string `xml:"name,attr"`
	Address string `xml:"address"`
	Allowed string `xml:"allowedNetwork,omitempty"`
}

type guiXML struct {
	Enabled bool   `xml:"enabled,attr"`
	TLS     bool   `xml:"tls,attr"`
	Address string `xml:"address"`
	Mode    string `xml:"unixSocketPermissions"`
	APIKey  string `xml:"apikey"`
}

type optionsXML struct {
	Listen         string `xml:"listenAddress"`
	GlobalAnnounce bool   `xml:"globalAnnounceEnabled"`
	LocalAnnounce  bool   `xml:"localAnnounceEnabled"`
	Relays         bool   `xml:"relaysEnabled"`
	NAT            bool   `xml:"natEnabled"`
	UsageReports   int    `xml:"urAccepted"`
	CrashReports   bool   `xml:"crashReportingEnabled"`
	UpgradeEvery   int    `xml:"autoUpgradeIntervalH"`
	Browser        bool   `xml:"startBrowser"`
	Reconnect      int    `xml:"reconnectionIntervalS"`
}

// render writes the whole configuration of Syncthing. It leaves out every
// device that is not in the user's list any more. ok is false when there is
// nothing to sync.
func (s *Store) render(st State, list []devices.Device, local netip.AddrPort, peerPort uint16) (data []byte, ok bool, err error) {
	byName := map[string]devices.Device{}
	for _, d := range list {
		byName[d.Name] = d
	}
	c := configXML{
		Version: st.Identity.ConfigVersion,
		Devices: []deviceXML{{ID: st.Identity.SyncthingID, Name: "this device", Address: "dynamic"}},
		GUI:     guiXML{Enabled: true, Address: s.socket(), Mode: "0600", APIKey: st.Identity.APIKey},
		Options: optionsXML{Listen: "tcp://" + local.String(), UsageReports: -1, Reconnect: 15},
	}
	known := map[string]bool{}
	for _, f := range st.Folders {
		out := folderXML{
			ID: f.ID, Label: f.Name(), Path: f.Path, Type: "sendreceive",
			Watch: true, WatchDelay: 1, Rescan: 3600,
			Devices: []idXML{{st.Identity.SyncthingID}},
			// The five last versions of a file, for up to 30 days.
			Versioning: versioningXML{"simple", []paramXML{{"keep", "5"}, {"cleanoutDays", "30"}}},
		}
		for _, p := range f.Peers {
			d, mine := byName[p.Device]
			if !mine {
				continue
			}
			out.Devices = append(out.Devices, idXML{p.SyncthingID})
			if !known[p.SyncthingID] {
				known[p.SyncthingID] = true
				c.Devices = append(c.Devices, deviceXML{
					ID: p.SyncthingID, Name: d.Name,
					Address: "tcp://" + netip.AddrPortFrom(d.IP, peerPort).String(),
					Allowed: netip.PrefixFrom(d.IP, d.IP.BitLen()).String(),
				})
			}
		}
		if len(out.Devices) > 1 {
			c.Folders = append(c.Folders, out)
		}
	}
	data, err = xml.MarshalIndent(c, "", "  ")
	return data, len(c.Folders) > 0, err
}

func (s *Store) socket() string { return filepath.Join(s.home(), "api.sock") }
