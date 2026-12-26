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

// Folders and devices are written to the file as XML, and sent as JSON to a
// Syncthing that already runs.

type folderXML struct {
	ID         string        `xml:"id,attr" json:"id"`
	Label      string        `xml:"label,attr" json:"label"`
	Path       string        `xml:"path,attr" json:"path"`
	Type       string        `xml:"type,attr" json:"type"`
	Paused     bool          `xml:"paused" json:"paused"`
	Watch      bool          `xml:"fsWatcherEnabled,attr" json:"fsWatcherEnabled"`
	WatchDelay int           `xml:"fsWatcherDelayS,attr" json:"fsWatcherDelayS"`
	Rescan     int           `xml:"rescanIntervalS,attr" json:"rescanIntervalS"`
	Devices    []idXML       `xml:"device" json:"devices"`
	Versioning versioningXML `xml:"versioning" json:"versioning"`
}

type idXML struct {
	ID string `xml:"id,attr" json:"deviceID"`
}

type versioningXML struct {
	Type   string            `xml:"type,attr" json:"type"`
	Params []paramXML        `xml:"param" json:"-"`
	ByKey  map[string]string `xml:"-" json:"params"`
}

type paramXML struct {
	Key string `xml:"key,attr"`
	Val string `xml:"val,attr"`
}

type deviceXML struct {
	ID      string   `xml:"id,attr" json:"deviceID"`
	Name    string   `xml:"name,attr" json:"name"`
	Address []string `xml:"address" json:"addresses"`
	Allowed []string `xml:"allowedNetwork" json:"allowedNetworks"`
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
	limits
}

// render writes the whole configuration of Syncthing. It leaves out every
// device that is not in the user's list any more. It is nil when there is
// nothing to sync.
func (s *Store) render(st State, list []devices.Device, local netip.AddrPort, peerPort uint16) *configXML {
	byName := map[string]devices.Device{}
	for _, d := range list {
		byName[d.Name] = d
	}
	c := configXML{
		Version: st.Identity.ConfigVersion,
		Devices: []deviceXML{{ID: st.Identity.SyncthingID, Name: "this device", Address: []string{"dynamic"}}},
		GUI:     guiXML{Enabled: true, Address: s.socket(), Mode: "0600", APIKey: st.Identity.APIKey},
		Options: optionsXML{Listen: "tcp://" + local.String(), UsageReports: -1, Reconnect: 5, limits: limitsFor(st.Limit)},
	}
	known := map[string]bool{}
	for _, f := range st.Folders {
		out := folderXML{
			ID: f.ID, Label: f.Name(), Path: f.Path, Type: f.Mode.folderType(), Paused: f.Paused,
			Watch: true, WatchDelay: 1, Rescan: 3600,
			Devices: []idXML{{st.Identity.SyncthingID}},
			// The five last versions of a file, for up to 30 days.
			Versioning: versioningXML{
				Type:   "simple",
				Params: []paramXML{{"keep", "5"}, {"cleanoutDays", "30"}},
				ByKey:  map[string]string{"keep": "5", "cleanoutDays": "30"},
			},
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
					Address: []string{"tcp://" + netip.AddrPortFrom(d.IP, peerPort).String()},
					Allowed: []string{netip.PrefixFrom(d.IP, d.IP.BitLen()).String()},
				})
			}
		}
		if len(out.Devices) > 1 {
			c.Folders = append(c.Folders, out)
		}
	}
	if len(c.Folders) == 0 {
		return nil
	}
	return &c
}

func (s *Store) socket() string { return filepath.Join(s.home(), "api.sock") }
