//go:build fluidui && !server && !android

package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
)

func (n *NativeUI) closeModal() {
	n.activeDialogID = ""
	n.replaceChildren("modal-host")
}

func (n *NativeUI) showModal(id, title, desc string, widthPx float64, body fluidui.Element, footer fluidui.Element) {
	n.closeModal()
	n.activeDialogID = id

	contentID := id + "-content"
	footerID := id + "-footer"
	bodyEl := fluidui.FlexColumn(body).ID(contentID).Fill()
	children := []fluidui.Element{bodyEl}

	opts := fluidui.DialogOptions{ContentID: contentID}
	if footer.Widget != nil {
		footerEl := fluidui.FlexRow(footer).ID(footerID).Fill()
		children = append(children, footerEl)
		opts.FooterID = footerID
	}

	dlg := fluidui.NewDialog(fluidui.DialogProps{
		Title:       title,
		Description: desc,
		Options:     opts,
		Open:        true,
		OnOpenChange: func(open bool) {
			if !open {
				n.closeModal()
			}
		},
	}, children...).ID(id)
	if widthPx > 0 {
		dlg = dlg.Width(fluidui.Px(widthPx))
	}

	n.replaceChildren("modal-host", dlg)
}

func (n *NativeUI) showConnectionFormDialog(edit *session.ConnectionConfig, defaultGroupID string) {
	isEdit := edit != nil && edit.ID != ""
	cfg := session.ConnectionConfig{
		Type:     "ssh",
		Port:     22,
		AuthType: "password",
	}
	if defaultGroupID != "" && defaultGroupID != "__ungrouped__" {
		g := defaultGroupID
		cfg.GroupId = &g
	}
	if edit != nil {
		cfg = *edit
	}
	if cfg.Type == "" {
		cfg.Type = "ssh"
	}
	if cfg.AuthType == "" {
		cfg.AuthType = "password"
	}

	initGroup := connGroupID(cfg)
	if initGroup == "" {
		initGroup = "__none__"
	}
	initTunnel := cfg.TunnelSSHConnID
	if initTunnel == "" {
		initTunnel = "__none__"
	}
	initIdentity := cfg.IdentityId
	if initIdentity == "" {
		initIdentity = "__none__"
	}
	initProxy := cfg.ProxyId
	if initProxy == "" {
		initProxy = "__none__"
	}

	nameProp := fluidui.NewProperty(cfg.Name)
	kind := cfg.Type
	if kind == "container" {
		kind = "docker"
	}
	if kind == "database" && cfg.DBType != "" {
		kind = cfg.DBType
	}
	typeProp := fluidui.NewProperty(kind)
	hostProp := fluidui.NewProperty(cfg.Host)
	portProp := fluidui.NewProperty(strconv.Itoa(cfg.Port))
	userProp := fluidui.NewProperty(cfg.User)
	passProp := fluidui.NewProperty(cfg.Password)
	keyPathProp := fluidui.NewProperty(cfg.KeyPath)
	authProp := fluidui.NewProperty(cfg.AuthType)
	groupProp := fluidui.NewProperty(initGroup)
	tunnelProp := fluidui.NewProperty(initTunnel)
	identityProp := fluidui.NewProperty(initIdentity)
	proxyProp := fluidui.NewProperty(initProxy)
	dbNameProp := fluidui.NewProperty(cfg.DBName)
	remarkProp := fluidui.NewProperty(cfg.Remark)
	testResProp := fluidui.NewProperty("")

	typeOpts := []fluidui.SelectOption{
		{Value: "ssh", Label: "SSH"},
		{Value: "local", Label: n.T("conn.localTerminal")},
		{Value: "sftp", Label: "SFTP"},
		{Value: "ftp", Label: "FTP / FTPS"},
		{Value: "smb", Label: "SMB"},
		{Value: "webdav", Label: "WebDAV"},
		{Value: "s3", Label: "S3"},
		{Value: "telnet", Label: "Telnet"},
		{Value: "serial", Label: "Serial"},
		{Value: "mosh", Label: "Mosh"},
		{Value: "winrm", Label: "WinRM"},
		{Value: "rdp", Label: "RDP (WebView)"},
		{Value: "vnc", Label: "VNC (WebView)"},
		{Value: "spice", Label: "SPICE (WebView)"},
		{Value: "web", Label: "Web (WebView)"},
		{Value: "mysql", Label: "MySQL / MariaDB"},
		{Value: "postgres", Label: "PostgreSQL"},
		{Value: "sqlite", Label: "SQLite"},
		{Value: "mssql", Label: "SQL Server"},
		{Value: "oracle", Label: "Oracle"},
		{Value: "clickhouse", Label: "ClickHouse"},
		{Value: "redis", Label: "Redis / Valkey"},
		{Value: "mongodb", Label: "MongoDB"},
		{Value: "elasticsearch", Label: "Elasticsearch"},
		{Value: "docker", Label: "Docker / Podman"},
		{Value: "k8s", Label: "Kubernetes"},
		{Value: "monitor", Label: n.T("header.monitor")},
	}

	n.mu.RLock()
	groupOpts := []fluidui.SelectOption{{Value: "__none__", Label: n.T("conn.noGroup")}}
	for _, g := range n.groups {
		groupOpts = append(groupOpts, fluidui.SelectOption{Value: g.ID, Label: g.Name})
	}
	tunnelOpts := []fluidui.SelectOption{{Value: "__none__", Label: n.T("conn.colorNone")}}
	for _, c := range n.connections {
		if c.Type == "ssh" && c.ID != cfg.ID {
			tunnelOpts = append(tunnelOpts, fluidui.SelectOption{Value: c.ID, Label: c.Name})
		}
	}
	n.mu.RUnlock()

	identityOpts := []fluidui.SelectOption{{Value: "__none__", Label: n.T("conn.colorNone")}}
	if idStore, err := n.app.LoadIdentities(); err == nil {
		for _, id := range idStore.Identities {
			identityOpts = append(identityOpts, fluidui.SelectOption{Value: id.ID, Label: id.Name})
		}
	}
	proxyOpts := []fluidui.SelectOption{
		{Value: "__none__", Label: n.T("conn.colorNone")},
		{Value: session.ProxyIDSystem, Label: "System Proxy"},
	}
	if pxStore, err := n.app.LoadProxies(); err == nil {
		for _, px := range pxStore.Proxies {
			proxyOpts = append(proxyOpts, fluidui.SelectOption{Value: px.ID, Label: px.Name})
		}
	}

	authOpts := []fluidui.SelectOption{
		{Value: "password", Label: n.T("conn.password")},
		{Value: "key", Label: n.T("conn.keyPath")},
		{Value: "identity", Label: "Identity"},
		{Value: "none", Label: n.T("conn.colorNone")},
	}

	buildConfig := func() session.ConnectionConfig {
		out := cfg
		if out.ID == "" {
			out.ID = uuid.NewString()
		}
		out.Name = strings.TrimSpace(nameProp.Get())
		out.Type = typeProp.Get()
		if out.Type == "docker" {
			out.Type = "container"
		}
		out.Host = strings.TrimSpace(hostProp.Get())
		if pVal, err := strconv.Atoi(strings.TrimSpace(portProp.Get())); err == nil && pVal > 0 {
			out.Port = pVal
		}
		out.User = strings.TrimSpace(userProp.Get())
		out.Password = passProp.Get()
		out.KeyPath = strings.TrimSpace(keyPathProp.Get())
		out.AuthType = authProp.Get()
		if g := strings.TrimSpace(groupProp.Get()); g != "" && g != "__none__" {
			out.GroupId = &g
		} else {
			out.GroupId = nil
		}
		if t := strings.TrimSpace(tunnelProp.Get()); t != "" && t != "__none__" {
			out.TunnelSSHConnID = t
		} else {
			out.TunnelSSHConnID = ""
		}
		if idv := strings.TrimSpace(identityProp.Get()); idv != "" && idv != "__none__" {
			out.IdentityId = idv
		} else {
			out.IdentityId = ""
		}
		if pxv := strings.TrimSpace(proxyProp.Get()); pxv != "" && pxv != "__none__" {
			out.ProxyId = pxv
		} else {
			out.ProxyId = ""
		}
		out.DBName = strings.TrimSpace(dbNameProp.Get())
		out.Remark = strings.TrimSpace(remarkProp.Get())
		switch out.Type {
		case "mysql", "postgres", "sqlite", "mssql", "oracle", "clickhouse":
			out.DBType = out.Type
			out.Type = "database"
		}
		if out.Name == "" {
			if out.Host != "" {
				out.Name = out.Host
			} else {
				out.Name = strings.ToUpper(out.Type)
			}
		}
		return out
	}

	defaultPortForType := func(t string) string {
		switch t {
		case "ssh", "sftp", "mosh", "monitor":
			return "22"
		case "ftp":
			return "21"
		case "smb":
			return "445"
		case "telnet":
			return "23"
		case "winrm":
			return "5985"
		case "rdp":
			return "3389"
		case "vnc", "spice":
			return "5900"
		case "mysql":
			return "3306"
		case "postgres":
			return "5432"
		case "mssql":
			return "1433"
		case "oracle":
			return "1521"
		case "clickhouse":
			return "9000"
		case "redis":
			return "6379"
		case "mongodb":
			return "27017"
		case "elasticsearch":
			return "9200"
		default:
			return ""
		}
	}

	form := fluidui.FlexColumn(
		fluidui.FlexRow(
			fluidui.NewField(fluidui.FieldProps{Label: n.T("conn.name")},
				fluidui.Input().ID("cf-name").BindValue(nameProp).Placeholder(n.T("conn.namePlaceholder")),
			).Grow(1),
			fluidui.NewField(fluidui.FieldProps{Label: n.T("conn.type")},
				fluidui.NewSelect(fluidui.SelectProps{
					Value:   typeProp.Get(),
					Options: typeOpts,
					OnChange: func(v string) {
						typeProp.Set(v)
						if dp := defaultPortForType(v); dp != "" {
							portProp.Set(dp)
						}
					},
				}).ID("cf-type"),
			).Width(fluidui.Px(165)),
		).Gap(10).Fill(),
		fluidui.FlexRow(
			fluidui.NewField(fluidui.FieldProps{Label: n.T("conn.host")},
				fluidui.Input().ID("cf-host").BindValue(hostProp).Placeholder("127.0.0.1 / https://..."),
			).Grow(1),
			fluidui.NewField(fluidui.FieldProps{Label: n.T("conn.port")},
				fluidui.Input().ID("cf-port").BindValue(portProp).Placeholder("22"),
			).Width(fluidui.Px(90)),
		).Gap(10).Fill(),
		fluidui.FlexRow(
			fluidui.NewField(fluidui.FieldProps{Label: n.T("conn.user")},
				fluidui.Input().ID("cf-user").BindValue(userProp).Placeholder(n.T("conn.userPlaceholder")),
			).Grow(1),
			fluidui.NewField(fluidui.FieldProps{Label: n.T("conn.authType")},
				fluidui.NewSelect(fluidui.SelectProps{
					Value:    authProp.Get(),
					Options:  authOpts,
					OnChange: func(v string) { authProp.Set(v) },
				}).ID("cf-auth"),
			).Width(fluidui.Px(140)),
		).Gap(10).Fill(),
		fluidui.FlexRow(
			fluidui.NewField(fluidui.FieldProps{Label: n.T("conn.password")},
				passwordInput("cf-pass", passProp),
			).Grow(1),
			fluidui.NewField(fluidui.FieldProps{Label: n.T("conn.group")},
				fluidui.NewSelect(fluidui.SelectProps{
					Value:    groupProp.Get(),
					Options:  groupOpts,
					OnChange: func(v string) { groupProp.Set(v) },
				}).ID("cf-group"),
			).Width(fluidui.Px(160)),
		).Gap(10).Fill(),
		fluidui.FlexRow(
			fluidui.NewField(fluidui.FieldProps{Label: n.T("conn.keyPath")},
				fluidui.Input().ID("cf-key").BindValue(keyPathProp).Placeholder(n.T("conn.keyPathPlaceholder")),
			).Grow(1),
			fluidui.NewField(fluidui.FieldProps{Label: n.T("conn.tunnel")},
				fluidui.NewSelect(fluidui.SelectProps{
					Value:    tunnelProp.Get(),
					Options:  tunnelOpts,
					OnChange: func(v string) { tunnelProp.Set(v) },
				}).ID("cf-tunnel"),
			).Width(fluidui.Px(160)),
		).Gap(10).Fill(),
		fluidui.FlexRow(
			fluidui.NewField(fluidui.FieldProps{Label: "Identity"},
				fluidui.NewSelect(fluidui.SelectProps{
					Value:    identityProp.Get(),
					Options:  identityOpts,
					OnChange: func(v string) { identityProp.Set(v) },
				}).ID("cf-identity"),
			).Grow(1),
			fluidui.NewField(fluidui.FieldProps{Label: "Proxy"},
				fluidui.NewSelect(fluidui.SelectProps{
					Value:    proxyProp.Get(),
					Options:  proxyOpts,
					OnChange: func(v string) { proxyProp.Set(v) },
				}).ID("cf-proxy"),
			).Grow(1),
		).Gap(10).Fill(),
		fluidui.FlexRow(
			fluidui.NewField(fluidui.FieldProps{Label: n.T("db.database")},
				fluidui.Input().ID("cf-dbname").BindValue(dbNameProp).Placeholder("default / db name"),
			).Grow(1),
			fluidui.NewField(fluidui.FieldProps{Label: n.T("conn.remark")},
				fluidui.Input().ID("cf-remark").BindValue(remarkProp).Placeholder(n.T("conn.remark")),
			).Grow(1),
		).Gap(10).Fill(),
		fluidui.Text("").BindText(testResProp).FontSize(11).Color(n.palette.Accent),
	).Gap(10).Fill()

	footer := fluidui.FlexRow(
		fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{
			Variant: fluidui.Ghost,
			OnClick: n.closeModal,
		}).ID("cf-cancel"),
		fluidui.NewButton("Vue", fluidui.ButtonProps{OnClick: func() {
			c := buildConfig()
			n.closeModal()
			if !isEdit {
				c.ID = ""
			}
			n.openCompanion("fluid:edit", c)
		}}).ID("cf-advanced"),
		fluidui.NewButton("Test", fluidui.ButtonProps{
			Variant: fluidui.Ghost,
			OnClick: func() {
				c := buildConfig()
				testResProp.Set("Testing...")
				go func() {
					msg, err := n.app.TestConnection(c)
					n.post(func() {
						if err != nil {
							testResProp.Set("Error: " + err.Error())
						} else {
							testResProp.Set("OK: " + msg)
						}
					})
				}()
			},
		}).ID("cf-test"),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(n.T("conn.connect"), fluidui.ButtonProps{
			Variant: fluidui.Outline,
			OnClick: func() {
				c := buildConfig()
				n.closeModal()
				n.openConnection(c)
			},
		}).ID("cf-connect-only"),
		fluidui.NewButton(n.T("common.save"), fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			OnClick: func() {
				c := buildConfig()
				n.closeModal()
				go func() {
					if err := n.upsertConnection(c); err != nil {
						n.toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
						return
					}
					n.post(func() {
						n.renderSidebar()
						if t := n.activeTab(); t != nil && t.Type == tabTypeStart {
							n.renderActiveTab()
						}
					})
				}()
			},
		}).ID("cf-save"),
		fluidui.NewButton(n.T("conn.saveConnect"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			Icons:   fluidui.IconSlots{Leading: lucide.Play, Options: fluidui.IconOptions{}},
			OnClick: func() {
				c := buildConfig()
				n.closeModal()
				go func() {
					if err := n.upsertConnection(c); err != nil {
						n.toast(n.T("common.save"), err.Error(), fluidui.Destructive)
						return
					}
					n.post(func() {
						n.renderSidebar()
						n.openConnection(c)
					})
				}()
			},
		}).ID("cf-save-connect"),
	).Gap(8).Align(fluidui.AlignCenter).Fill()

	title := n.T("conn.newTitle")
	if isEdit {
		title = n.T("conn.editTitle")
	}
	n.showModal("dlg-conn-form", title, "", 580, form, footer)
}

func (n *NativeUI) showGroupDialog(edit *session.ConnectionGroup) {
	nameProp := fluidui.NewProperty("")
	if edit != nil {
		nameProp.Set(edit.Name)
	}
	body := fluidui.FlexColumn(
		fluidui.NewField(fluidui.FieldProps{Label: n.T("conn.groupName")},
			fluidui.Input().ID("grp-name-input").BindValue(nameProp).Placeholder(n.T("conn.groupName")),
		).Fill(),
	).Fill()

	footer := fluidui.FlexRow(
		fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{
			Variant: fluidui.Ghost,
			OnClick: n.closeModal,
		}).ID("grp-cancel"),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(n.T("common.save"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			OnClick: func() {
				name := strings.TrimSpace(nameProp.Get())
				if name == "" {
					return
				}
				n.closeModal()
				go func() {
					g := session.ConnectionGroup{ID: uuid.NewString()}
					if edit != nil {
						g = *edit
					}
					g.Name = name
					if err := n.upsertGroup(g); err != nil {
						n.toast(n.T("common.save"), err.Error(), fluidui.Destructive)
						return
					}
					n.post(func() {
						n.renderSidebar()
						if t := n.activeTab(); t != nil && t.Type == tabTypeStart {
							n.renderActiveTab()
						}
					})
				}()
			},
		}).ID("grp-save"),
	).Gap(8).Fill()

	n.showModal("dlg-group", n.T("conn.newGroupTitle"), "", 400, body, footer)
}

func (n *NativeUI) showAboutDialog() {
	p := n.palette
	body := fluidui.FlexColumn(
		fluidui.FlexRow(
			fluidui.NewIcon(lucide.Terminal, fluidui.IconOptions{Color: p.Accent}).Width(fluidui.Px(28)).Height(fluidui.Px(28)),
			fluidui.FlexColumn(
				fluidui.Text("uniTerm").FontSize(20).Weight(700).Color(p.TextPrimary),
				fluidui.Text(fmt.Sprintf("Version %s · Native FluidUI (Wails v3.2)", Version)).FontSize(12).Color(p.TextMuted),
			).Gap(2),
		).Gap(12).Align(fluidui.AlignCenter),
		fluidui.Text("All-in-one native GPU-rendered terminal, SFTP, database, container, Kubernetes, and AI operations workstation.").FontSize(13).Color(p.TextSecondary),
	).Gap(12).Fill()

	footer := fluidui.FlexRow(
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(n.T("common.close"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			OnClick: n.closeModal,
		}).ID("about-close"),
	).Fill()

	n.showModal("dlg-about", n.T("settings.about"), "", 460, body, footer)
}

func (n *NativeUI) upsertConnection(c session.ConnectionConfig) error {
	n.storeWrite.Lock()
	defer n.storeWrite.Unlock()
	data, err := n.app.LoadConnections()
	if err != nil {
		return err
	}
	replaced := false
	for i := range data.Connections {
		if data.Connections[i].ID == c.ID {
			data.Connections[i] = c
			replaced = true
			break
		}
	}
	if !replaced {
		data.Connections = append(data.Connections, c)
	}
	return n.app.SaveConnections(data)
}

func (n *NativeUI) upsertGroup(g session.ConnectionGroup) error {
	n.storeWrite.Lock()
	defer n.storeWrite.Unlock()
	data, err := n.app.LoadConnections()
	if err != nil {
		return err
	}
	replaced := false
	for i := range data.Groups {
		if data.Groups[i].ID == g.ID {
			data.Groups[i] = g
			replaced = true
			break
		}
	}
	if !replaced {
		data.Groups = append(data.Groups, g)
	}
	return n.app.SaveConnections(data)
}

func passwordInput(id string, p *fluidui.Property[string]) fluidui.Element {
	e := fluidui.Input().ID(id).BindValue(p).Placeholder("••••••••")
	e.Widget.Password = true
	return e
}
func (n *NativeUI) confirmAction(title, target string, run func()) {
	n.showModal("native-confirm", title, "", 450, fluidui.Text(target), fluidui.FlexRow(
		fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{OnClick: n.closeModal}),
		fluidui.NewButton(title, fluidui.ButtonProps{Variant: fluidui.Destructive, OnClick: func() { n.closeModal(); run() }}),
	).Gap(10))
}
