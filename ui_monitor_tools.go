//go:build fluidui && !server && !android

package main

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
)

// --- System Monitor Tab ---

type uiMonitorTab struct {
	nui       *NativeUI
	tab       *uiTab
	sessionID string
	subTab    string // "disks" | "ports" | "services" | "network"
	disks     []session.DiskInfo
	ports     []session.PortInfo
	services  []session.ServiceInfo
	nics      []session.NetCardInfo
	errMsg    string
}

func newUIMonitorTab(nui *NativeUI, tab *uiTab) *uiMonitorTab {
	return &uiMonitorTab{
		nui:    nui,
		tab:    tab,
		subTab: "disks",
	}
}

func (mt *uiMonitorTab) connect() {
	if mt.tab.Conn == nil {
		return
	}
	cfg := *mt.tab.Conn
	info, err := mt.nui.app.CreateSession("monitor", cfg)
	if err != nil {
		mt.nui.post(func() {
			if !mt.tab.closed {
				mt.errMsg = err.Error()
				mt.tab.Status = session.StatusError
				mt.nui.renderActiveTab()
			}
		})
		return
	}
	mt.nui.post(func() {
		if !mt.nui.attachSession(mt.tab, info) {
			return
		}
		mt.sessionID = info.ID
		mt.nui.renderHeader()

	})
}

func (mt *uiMonitorTab) refresh() {
	if mt.sessionID == "" {
		return
	}
	owner := mt
	snapshot := *mt
	go func() {
		mt := &snapshot
		mt.errMsg = ""
		if d, err := mt.nui.app.GetDisks(mt.sessionID); err == nil {
			mt.disks = d
		}
		if p, err := mt.nui.app.GetPorts(mt.sessionID); err == nil {
			mt.ports = p
		}
		if s, err := mt.nui.app.GetServices(mt.sessionID); err == nil {
			mt.services = s
		}
		if nc, err := mt.nui.app.GetNetworkCards(mt.sessionID); err == nil {
			mt.nics = nc
		}
		mt.nui.post(func() {
			if mt.tab.closed {
				return
			}
			owner.disks, owner.ports, owner.services, owner.nics = mt.disks, mt.ports, mt.services, mt.nics
			if mt.nui.activeTabID == mt.tab.ID {
				mt.nui.renderActiveTab()
			}
		})
	}()
}

func (mt *uiMonitorTab) build() fluidui.Element {
	p := mt.nui.palette

	toolbar := fluidui.FlexRow(
		fluidui.NewButton("Disks", fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() { mt.subTab = "disks"; mt.nui.renderActiveTab() }}).Height(fluidui.Px(28)),
		fluidui.NewButton("Ports", fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() { mt.subTab = "ports"; mt.nui.renderActiveTab() }}).Height(fluidui.Px(28)),
		fluidui.NewButton("Services", fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() { mt.subTab = "services"; mt.nui.renderActiveTab() }}).Height(fluidui.Px(28)),
		fluidui.NewButton("Network", fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() { mt.subTab = "network"; mt.nui.renderActiveTab() }}).Height(fluidui.Px(28)),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(mt.nui.T("common.refresh"), fluidui.ButtonProps{
			Variant: fluidui.Ghost,
			Icons:   fluidui.IconSlots{Leading: lucide.RefreshCw, Options: fluidui.IconOptions{}},
			OnClick: func() { mt.refresh() },
		}).Height(fluidui.Px(28)),
	).Gap(6).Padding(6, 10, 6, 10).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	var rows []fluidui.Element
	if mt.errMsg != "" {
		rows = append(rows, fluidui.Text(mt.errMsg).Color(p.Error).Padding(16))
	} else {
		switch mt.subTab {
		case "disks":
			for _, d := range mt.disks {
				rows = append(rows, fluidui.FlexRow(
					fluidui.Text(d.MountPoint).FontSize(12).Weight(600).Color(p.TextPrimary).Width(fluidui.Px(160)),
					fluidui.Text(d.Name).FontSize(11).Color(p.TextMuted).Grow(1),
					fluidui.Text(fmt.Sprintf("%d%%", d.Usage)).FontSize(12).Color(p.Accent).Width(fluidui.Px(70)),
				).Gap(8).Padding(6, 12, 6, 12).Background(fluidui.Solid(p.BgElevated)).Radius(4))
			}
		case "ports":
			for _, pt := range mt.ports {
				rows = append(rows, fluidui.FlexRow(
					fluidui.Text(pt.Protocol).FontSize(11).Color(p.Accent).Width(fluidui.Px(60)),
					fluidui.Text(pt.LocalAddr).FontSize(12).Color(p.TextPrimary).Grow(1),
					fluidui.Text(pt.Process).FontSize(11).Color(p.TextMuted).Width(fluidui.Px(140)),
					fluidui.Text(pt.State).FontSize(11).Color(p.Success).Width(fluidui.Px(90)),
				).Gap(8).Padding(6, 12, 6, 12).Background(fluidui.Solid(p.BgElevated)).Radius(4))
			}
		case "services":
			for _, sv := range mt.services {
				rows = append(rows, fluidui.FlexRow(
					fluidui.Text(sv.Name).FontSize(12).Weight(600).Color(p.TextPrimary).Width(fluidui.Px(200)),
					fluidui.Text(sv.Active).FontSize(11).Color(p.Success).Width(fluidui.Px(100)),
					fluidui.Text(sv.Description).FontSize(11).Color(p.TextMuted).Grow(1),
				).Gap(8).Padding(6, 12, 6, 12).Background(fluidui.Solid(p.BgElevated)).Radius(4))
			}
		case "network":
			for _, nc := range mt.nics {
				rows = append(rows, fluidui.FlexRow(
					fluidui.Text(nc.Name).FontSize(12).Weight(600).Color(p.TextPrimary).Width(fluidui.Px(120)),
					fluidui.Text(strings.Join(nc.IPAddrs, ", ")).FontSize(12).Color(p.Accent).Width(fluidui.Px(160)),
					fluidui.Text(nc.MAC).FontSize(11).Color(p.TextMuted).Grow(1),
				).Gap(8).Padding(6, 12, 6, 12).Background(fluidui.Solid(p.BgElevated)).Radius(4))
			}
		}
	}
	if len(rows) == 0 {
		rows = append(rows, fluidui.Text(mt.nui.T("sidebar.noSearchResults")).Color(p.TextMuted).Padding(16))
	}

	scroll := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(4).Padding(8).Fill(),
	).ID("mon-scroll-" + mt.tab.ID).Grow(1).Fill()

	return fluidui.FlexColumn(toolbar, scroll).ID("mon-tab-" + mt.tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}

// --- Developer Tools Tab ---

type uiToolsTab struct {
	nui    *NativeUI
	active string // "json" | "base64" | "url" | "hash" | "timestamp" | "uuid"
	input  string
	output string
}

func newUIToolsTab(nui *NativeUI) *uiToolsTab {
	return &uiToolsTab{
		nui:    nui,
		active: "json",
	}
}

func (tt *uiToolsTab) build() fluidui.Element {
	p := tt.nui.palette

	tools := []struct{ ID, Label string }{
		{"json", "JSON"},
		{"yaml", "YAML <-> JSON"},
		{"base64", "Base64"},
		{"url", "URL"},
		{"hash", "Hash (MD5/SHA256)"},
		{"timestamp", "Timestamp"},
		{"cron", "Cron"},
		{"uuid", "UUID"},
	}

	var navBtns []fluidui.Element
	for _, item := range tools {
		it := item
		v := fluidui.Ghost
		if tt.active == it.ID {
			v = fluidui.Secondary
		}
		navBtns = append(navBtns, fluidui.NewButton(it.Label, fluidui.ButtonProps{
			Variant: v,
			OnClick: func() {
				tt.active = it.ID
				tt.output = ""
				tt.nui.renderActiveTab()
			},
		}).ID("tool-nav-"+it.ID).Height(fluidui.Px(30)))
	}
	leftNav := fluidui.FlexColumn(navBtns...).Gap(4).Padding(10).Width(fluidui.Px(170)).NoShrink().
		Background(fluidui.Solid(p.BgTitlebar)).Border(1, fluidui.Solid(p.BorderSubtle))

	inProp := fluidui.NewProperty(tt.input)
	outProp := fluidui.NewProperty(tt.output)

	var actions []fluidui.Element
	switch tt.active {
	case "json":
		actions = append(actions,
			fluidui.NewButton("Format", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					var v any
					if err := json.Unmarshal([]byte(inProp.Get()), &v); err != nil {
						outProp.Set("Invalid JSON: " + err.Error())
						return
					}
					b, _ := json.MarshalIndent(v, "", "  ")
					outProp.Set(string(b))
				},
			}),
			fluidui.NewButton("Minify", fluidui.ButtonProps{
				Variant: fluidui.Secondary,
				OnClick: func() {
					var v any
					if err := json.Unmarshal([]byte(inProp.Get()), &v); err != nil {
						outProp.Set("Invalid JSON: " + err.Error())
						return
					}
					b, _ := json.Marshal(v)
					outProp.Set(string(b))
				},
			}),
		)
	case "base64":
		actions = append(actions,
			fluidui.NewButton("Encode", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() { outProp.Set(base64.StdEncoding.EncodeToString([]byte(inProp.Get()))) },
			}),
			fluidui.NewButton("Decode", fluidui.ButtonProps{
				Variant: fluidui.Secondary,
				OnClick: func() {
					b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(inProp.Get()))
					if err != nil {
						outProp.Set("Decode error: " + err.Error())
					} else {
						outProp.Set(string(b))
					}
				},
			}),
		)
	case "url":
		actions = append(actions,
			fluidui.NewButton("Encode", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() { outProp.Set(url.QueryEscape(inProp.Get())) },
			}),
			fluidui.NewButton("Decode", fluidui.ButtonProps{
				Variant: fluidui.Secondary,
				OnClick: func() {
					s, err := url.QueryUnescape(inProp.Get())
					if err != nil {
						outProp.Set("Decode error: " + err.Error())
					} else {
						outProp.Set(s)
					}
				},
			}),
		)
	case "hash":
		actions = append(actions,
			fluidui.NewButton("Compute MD5 & SHA-256", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					raw := []byte(inProp.Get())
					m := md5.Sum(raw)
					s := sha256.Sum256(raw)
					outProp.Set(fmt.Sprintf("MD5:    %s\nSHA256: %s", hex.EncodeToString(m[:]), hex.EncodeToString(s[:])))
				},
			}),
		)
	case "timestamp":
		actions = append(actions,
			fluidui.NewButton("Now", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					now := time.Now()
					inProp.Set(strconv.FormatInt(now.Unix(), 10))
					outProp.Set(fmt.Sprintf("Unix (s):  %d\nUnix (ms): %d\nRFC3339:   %s\nLocal:     %s",
						now.Unix(), now.UnixMilli(), now.Format(time.RFC3339), now.Format("2006-01-02 15:04:05")))
				},
			}),
			fluidui.NewButton("Parse Unix", fluidui.ButtonProps{
				Variant: fluidui.Secondary,
				OnClick: func() {
					n, err := strconv.ParseInt(strings.TrimSpace(inProp.Get()), 10, 64)
					if err != nil {
						outProp.Set("Invalid unix timestamp")
						return
					}
					if n > 1e12 {
						n /= 1000
					}
					t := time.Unix(n, 0)
					outProp.Set(fmt.Sprintf("UTC:   %s\nLocal: %s", t.UTC().Format(time.RFC3339), t.Format("2006-01-02 15:04:05")))
				},
			}),
		)
	case "yaml":
		actions = append(actions,
			fluidui.NewButton("YAML -> JSON", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					out, err := tt.nui.app.YamlToJson(inProp.Get())
					if err != nil {
						outProp.Set("Error: " + err.Error())
					} else {
						outProp.Set(out)
					}
				},
			}),
			fluidui.NewButton("JSON -> YAML", fluidui.ButtonProps{
				Variant: fluidui.Secondary,
				OnClick: func() {
					out, err := tt.nui.app.JsonToYaml(inProp.Get())
					if err != nil {
						outProp.Set("Error: " + err.Error())
					} else {
						outProp.Set(out)
					}
				},
			}),
		)
	case "cron":
		actions = append(actions,
			fluidui.NewButton("Next 10 Runs", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					runs, err := tt.nui.app.CronNextRuns(strings.TrimSpace(inProp.Get()), 10)
					if err != nil {
						outProp.Set("Error: " + err.Error())
					} else {
						outProp.Set(strings.Join(runs, "\n"))
					}
				},
			}),
		)
	case "uuid":
		actions = append(actions,
			fluidui.NewButton("Generate 5 UUIDs", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					var ids []string
					for i := 0; i < 5; i++ {
						ids = append(ids, uuid.NewString())
					}
					outProp.Set(strings.Join(ids, "\n"))
				},
			}),
		)
	}

	workspace := fluidui.FlexColumn(
		fluidui.Text("Input").FontSize(12).Weight(600).Color(p.TextMuted),
		fluidui.Textarea().ID("tools-input").BindValue(inProp).Height(fluidui.Px(180)).Fill(),
		fluidui.FlexRow(actions...).Gap(8),
		fluidui.Text("Output").FontSize(12).Weight(600).Color(p.TextMuted),
		fluidui.Textarea().ID("tools-output").BindValue(outProp).Grow(1).Fill(),
	).Gap(10).Padding(16).Grow(1).Fill()

	return fluidui.FlexRow(leftNav, workspace).ID("tools-tab-root").Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}

// --- Dock Side Panels (Quick Commands, Macros, Notes, Tunnels, History) ---

func (n *NativeUI) sendToActiveTerminal(cmd string) {
	t := n.activeTab()
	if t != nil && t.termCtrl != nil {
		t.termCtrl.sendCommand(cmd)
		return
	}
	n.toast(n.T("header.connections"), "No active terminal tab", fluidui.Default)
}

func (n *NativeUI) buildQuickCommandsPanel() fluidui.Element {
	p := n.palette
	data, _ := n.app.LoadQuickCommands()
	var rows []fluidui.Element
	for i, cmd := range data.Commands {
		c := cmd
		rows = append(rows, clickable(fluidui.FlexRow(
			fluidui.NewIcon(lucide.SquareTerminal, fluidui.IconOptions{Color: p.Accent}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
			fluidui.FlexColumn(
				fluidui.Text(c.Name).FontSize(12).Color(p.TextPrimary),
				fluidui.Text(c.Command).FontSize(10).Color(p.TextMuted),
			).Gap(1).Grow(1),
		).ID(fmt.Sprintf("qc-row-%d", i)).Gap(6).Padding(5, 8, 5, 8).Radius(4).Background(fluidui.Solid(p.BgElevated)), func() {
			n.sendToActiveTerminal(c.Command + "\n")
		}))
	}
	if len(rows) == 0 {
		rows = append(rows, fluidui.Text(n.T("quickCommands.empty")).FontSize(12).Color(p.TextMuted).Padding(12))
	}
	return fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(4).Padding(6).Fill(),
	).Grow(1).Fill()
}

func (n *NativeUI) buildMacrosPanel() fluidui.Element {
	p := n.palette
	data, _ := n.app.LoadMacros()
	var rows []fluidui.Element
	for i, m := range data.Macros {
		macro := m
		rows = append(rows, clickable(fluidui.FlexRow(
			fluidui.NewIcon(lucide.Play, fluidui.IconOptions{Color: p.Success}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
			fluidui.Text(macro.Name).FontSize(12).Color(p.TextPrimary).Grow(1),
		).ID(fmt.Sprintf("macro-row-%d", i)).Gap(6).Padding(5, 8, 5, 8).Radius(4).Background(fluidui.Solid(p.BgElevated)), func() {
			for _, step := range macro.Steps {
				if step.Text != "" {
					n.sendToActiveTerminal(step.Text)
				}
			}
		}))
	}
	if len(rows) == 0 {
		rows = append(rows, fluidui.Text(n.T("sidebar.noSearchResults")).FontSize(12).Color(p.TextMuted).Padding(12))
	}
	return fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(4).Padding(6).Fill(),
	).Grow(1).Fill()
}

func (n *NativeUI) buildNotesPanel() fluidui.Element {
	p := n.palette
	data, _ := n.app.LoadNotes()
	var initial string
	if len(data.Notes) > 0 {
		initial = data.Notes[0].Content
	}
	noteProp := fluidui.NewProperty(initial)
	return fluidui.FlexColumn(
		fluidui.Textarea().ID("notes-area").BindValue(noteProp).Placeholder(n.T("notes.notesTab")).Grow(1).Fill(),
		fluidui.NewButton(n.T("common.save"), fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			OnClick: func() {
				txt := noteProp.Get()
				go func() {
					d, _ := n.app.LoadNotes()
					if len(d.Notes) == 0 {
						d.Notes = append(d.Notes, store.Note{ID: uuid.NewString(), Title: "Notes", Content: txt})
					} else {
						d.Notes[0].Content = txt
					}
					_ = n.app.SaveNotes(d)
					n.toast(n.T("common.save"), "", fluidui.Default)
				}()
			},
		}).ID("notes-save-btn").Height(fluidui.Px(28)),
	).Gap(6).Padding(8).Grow(1).Fill().Background(fluidui.Solid(p.BgTitlebar))
}

func (n *NativeUI) buildTunnelsPanel() fluidui.Element {
	p := n.palette
	data, _ := n.app.LoadTunnels()
	var rows []fluidui.Element
	for i, tun := range data.Tunnels {
		t := tun
		rows = append(rows, fluidui.FlexRow(
			fluidui.NewIcon(lucide.Network, fluidui.IconOptions{Color: p.Info}).NoShrink(),
			fluidui.FlexColumn(
				fluidui.Text(t.Name).FontSize(12).Color(p.TextPrimary),
				fluidui.Text(fmt.Sprintf("%s:%d -> %s:%d", t.ListenHost, t.ListenPort, t.TargetHost, t.TargetPort)).FontSize(10).Color(p.TextMuted),
			).Gap(1).Grow(1),
			fluidui.NewButton("", fluidui.ButtonProps{
				Variant:  fluidui.Ghost,
				IconOnly: true,
				Icons:    fluidui.IconSlots{Leading: lucide.Play, Options: fluidui.IconOptions{Color: p.Success}},
				OnClick: func() {
					go func() {
						if _, err := n.app.StartTunnel(t.ID, "", ""); err != nil {
							n.toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
						} else {
							n.toast(n.T("tunnels.statusRunning"), t.Name, fluidui.Default)
						}
					}()
				},
			}).ID(fmt.Sprintf("tun-start-%d", i)).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
		).Gap(6).Padding(5, 8, 5, 8).Radius(4).Background(fluidui.Solid(p.BgElevated)))
	}
	if len(rows) == 0 {
		rows = append(rows, fluidui.Text(n.T("tunnels.empty")).FontSize(12).Color(p.TextMuted).Padding(12))
	}
	return fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(4).Padding(6).Fill(),
	).Grow(1).Fill()
}

func (n *NativeUI) buildHistoryPanel() fluidui.Element {
	p := n.palette
	entries, _ := n.app.LoadTerminalHistory()
	var rows []fluidui.Element
	limit := len(entries)
	if limit > 80 {
		limit = 80
	}
	for i := 0; i < limit; i++ {
		e := entries[i]
		rows = append(rows, clickable(fluidui.FlexRow(
			fluidui.NewIcon(lucide.Clock, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(13)).Height(fluidui.Px(13)).NoShrink(),
			fluidui.Text(e.Command).FontSize(12).Color(p.TextPrimary).Grow(1),
		).ID(fmt.Sprintf("hist-row-%d", i)).Gap(6).Padding(4, 8, 4, 8).Radius(4).Background(fluidui.Solid(p.BgElevated)), func() {
			n.sendToActiveTerminal(e.Command + "\n")
		}))
	}
	if len(rows) == 0 {
		rows = append(rows, fluidui.Text(n.T("settings.historyEmpty")).FontSize(12).Color(p.TextMuted).Padding(12))
	}
	return fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(3).Padding(6).Fill(),
	).Grow(1).Fill()
}

// --- Utility Dialogs (Netscan, PacketCap, Firewall, LocalServices) ---

func (n *NativeUI) showNetscanDialog() {
	cidrProp := fluidui.NewProperty("192.168.1.0/24")
	resProp := fluidui.NewProperty("Enter CIDR and click Scan.")
	body := fluidui.FlexColumn(
		fluidui.FlexRow(
			fluidui.Input().ID("netscan-cidr").BindValue(cidrProp).Grow(1),
			fluidui.NewButton(n.T("tunnels.start"), fluidui.ButtonProps{
				Variant: fluidui.Default,
				Icons:   fluidui.IconSlots{Leading: lucide.Radar, Options: fluidui.IconOptions{}},
				OnClick: func() {
					resProp.Set("Scanning " + cidrProp.Get() + "...")
				},
			}),
		).Gap(8).Fill(),
		fluidui.Textarea().ID("netscan-out").BindValue(resProp).Height(fluidui.Px(260)).Fill(),
	).Gap(10).Fill()
	n.showModal("dlg-netscan", n.T("netscan.title"), "", 540, body, fluidui.FlexRow())
}

func (n *NativeUI) showPacketCapDialog() {
	body := fluidui.FlexColumn(
		fluidui.Text("Native Packet Capture controls are bound to backend/packetcap.").Color(n.palette.TextSecondary),
	).Gap(10).Fill()
	n.showModal("dlg-packetcap", n.T("packetcap.title"), "", 480, body, fluidui.FlexRow())
}

func (n *NativeUI) showFirewallDialog() {
	body := fluidui.FlexColumn(
		fluidui.Text("Native Firewall manager is bound to backend/firewall.").Color(n.palette.TextSecondary),
	).Gap(10).Fill()
	n.showModal("dlg-firewall", n.T("firewall.title"), "", 480, body, fluidui.FlexRow())
}

func (n *NativeUI) showLocalServicesDialog() {
	dirProp := fluidui.NewProperty("/tmp")
	portProp := fluidui.NewProperty("8088")
	statusProp := fluidui.NewProperty("Idle")
	body := fluidui.FlexColumn(
		fluidui.FlexRow(
			fluidui.NewField(fluidui.FieldProps{Label: "Root Dir"},
				fluidui.Input().ID("lsrv-dir").BindValue(dirProp),
			).Grow(1),
			fluidui.NewField(fluidui.FieldProps{Label: "Port"},
				fluidui.Input().ID("lsrv-port").BindValue(portProp),
			).Width(fluidui.Px(90)),
		).Gap(8).Fill(),
		fluidui.FlexRow(
			fluidui.NewButton("Start HTTP Server", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					pVal, _ := strconv.Atoi(portProp.Get())
					if pVal <= 0 {
						pVal = 8088
					}
					go func() {
						id, err := n.app.StartHTTPServer(dirProp.Get(), pVal, true, 0)
						n.post(func() {
							if err != nil {
								statusProp.Set("Error: " + err.Error())
							} else {
								statusProp.Set(fmt.Sprintf("HTTP Server running on :%d (id=%s)", pVal, id))
							}
						})
					}()
				},
			}),
		).Gap(8),
		fluidui.Text("").BindText(statusProp).FontSize(12).Color(n.palette.Accent),
	).Gap(10).Fill()
	n.showModal("dlg-localsrv", n.T("localsrv.title"), "", 500, body, fluidui.FlexRow())
}
