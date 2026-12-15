package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	mui "github.com/egoist/mygo/ui"

	"github.com/coreaiutils/mcptray/internal/adapters"
	"github.com/coreaiutils/mcptray/internal/execenv"
	"github.com/coreaiutils/mcptray/internal/state"
	trayui "github.com/coreaiutils/mcptray/internal/ui"
)

type controller struct {
	ctx        context.Context
	cancel     context.CancelFunc
	windowMode bool

	resolver *execenv.Resolver
	oactl    *adapters.OactlClient
	mcpgw    *adapters.McpgwClient
	opq      *adapters.OpqClient
	store    *state.Store
	panel    *trayui.Panel

	tray      *mygo.Tray
	win       *mygo.Window
	quitting  bool
	lastIcon  state.HealthLevel
	stopWatch func()

	mu sync.Mutex
}

func newController(windowMode bool) *controller {
	ctx, cancel := context.WithCancel(context.Background())
	res := execenv.NewResolver()
	runner := &execenv.ExecRunner{Resolver: res}

	c := &controller{
		ctx:        ctx,
		cancel:     cancel,
		windowMode: windowMode,
		resolver:   res,
		oactl:      &adapters.OactlClient{Resolver: res, Runner: runner},
		mcpgw:      &adapters.McpgwClient{Resolver: res, Runner: runner},
		opq:        &adapters.OpqClient{Resolver: res, Runner: runner},
	}

	notifier := state.NewNotifier(c.sendNotification)
	c.store = state.NewStore(c.oactl, c.mcpgw, c.opq, notifier, c.onSnapshot)

	c.panel = trayui.NewPanel(trayui.Actions{
		RefreshAll: func(includeVault bool) {
			go c.store.RefreshAll(c.ctx, includeVault)
		},
		RefreshVault: func() {
			go func() { _ = c.store.RefreshVault(c.ctx) }()
		},
		Doctor: func() {
			go c.store.RunDoctor(c.ctx)
		},
		Login: func(conn string) {
			c.store.StartLogin(c.ctx, conn)
		},
		CancelLogin: func(conn string) {
			c.store.CancelLogin(conn)
		},
		RefreshConn: func(conn string) {
			go func() {
				c.store.SetLastAction("Refreshing " + conn + "...")
				if err := c.oactl.Refresh(c.ctx, conn); err != nil {
					c.store.SetLastAction(fmt.Sprintf("Refresh %s failed: %v", conn, err))
				} else {
					c.store.SetLastAction("Refreshed " + conn + ".")
				}
				_ = c.store.RefreshOactl(c.ctx)
			}()
		},
		Logout: func(conn string) {
			go func() {
				c.store.SetLastAction("Logging out " + conn + "...")
				if err := c.oactl.Logout(c.ctx, conn); err != nil {
					c.store.SetLastAction(fmt.Sprintf("Logout %s failed: %v", conn, err))
				} else {
					c.store.SetLastAction("Logged out " + conn + ".")
				}
				_ = c.store.RefreshOactl(c.ctx)
			}()
		},
		SchemaRefresh: func(conn string) {
			go func() {
				c.store.SetLastAction("Refreshing schema for " + conn + "...")
				if err := c.oactl.SchemaRefresh(c.ctx, conn); err != nil {
					c.store.SetLastAction(fmt.Sprintf("Schema refresh %s failed: %v", conn, err))
				} else {
					c.store.SetLastAction("Schema refreshed for " + conn + ".")
				}
				_ = c.store.RefreshOactl(c.ctx)
			}()
		},
		ExportMCPGW: func() {
			go func() {
				c.store.SetLastAction("Exporting connections to mcpgw...")
				if err := c.oactl.ExportMCPGW(c.ctx); err != nil {
					c.store.SetLastAction(fmt.Sprintf("Export failed: %v", err))
				} else {
					c.store.SetLastAction("Exported connections to mcpgw.")
				}
				_ = c.store.RefreshGateway(c.ctx)
			}()
		},
		RevokeSecret: func(name string) {
			go func() {
				c.store.SetLastAction("Revoking " + name + "...")
				if err := c.opq.Revoke(c.ctx, name); err != nil {
					c.store.SetLastAction(fmt.Sprintf("Revoke %s failed: %v", name, err))
				} else {
					c.store.SetLastAction("Revoked " + name + ".")
				}
				_ = c.store.RefreshVault(c.ctx)
				_ = c.store.RefreshOactl(c.ctx)
			}()
		},
		PruneSecrets: func() {
			go func() {
				c.store.SetLastAction("Pruning expired secrets...")
				msg, err := c.opq.Prune(c.ctx)
				if err != nil {
					c.store.SetLastAction(fmt.Sprintf("Prune failed: %v", err))
				} else if msg != "" {
					c.store.SetLastAction(msg)
				} else {
					c.store.SetLastAction("Pruned expired secrets.")
				}
				_ = c.store.RefreshVault(c.ctx)
			}()
		},
		Hide: c.hidePanel,
		Quit: mygo.App.Quit,
	})

	return c
}

func (c *controller) onSnapshot(snap state.Snapshot) {
	mygo.RunOnMain(func() {
		c.panel.SetSnapshot(snap)
		if c.win != nil {
			c.win.Invalidate()
		}
		health := snap.Health(time.Now())
		if c.tray != nil && health != c.lastIcon {
			c.lastIcon = health
			c.tray.SetIcon(trayui.TrayIconPNG(health, mygo.Theme.IsDark()), runtime.GOOS == "darwin" && health != state.HealthError)
		}
	})
}

func (c *controller) sendNotification(alert state.Alert) {
	if !mygo.NotificationsSupported() {
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{
		Title: alert.Title,
		Body:  alert.Body,
	})
	conn := alert.ConnName
	n.OnClick(func() {
		c.openPanel()
		if alert.Kind == state.AlertReauthRequired {
			c.store.StartLogin(c.ctx, conn)
		}
	})
	_ = n.Show()
}

func (c *controller) hidePanel() {
	c.mu.Lock()
	win := c.win
	c.mu.Unlock()
	if win == nil {
		return
	}
	if c.windowMode {
		win.Hide()
	} else {
		win.Close()
	}
}

func (c *controller) openPanel() {
	c.mu.Lock()
	existing := c.win
	c.mu.Unlock()

	if existing != nil {
		existing.Show()
		existing.Focus()
		return
	}

	if c.windowMode || c.tray == nil {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:   "mcptray",
			Width:   460,
			Height:  580,
			Content: mui.View(c.panel.View),
		})
		win.OnClose(func(e *mygo.CloseEvent) {
			if !c.quitting && c.tray != nil {
				e.PreventDefault()
				win.Hide()
			}
		})
		c.mu.Lock()
		c.win = win
		c.mu.Unlock()
		return
	}

	flyout := mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:      c.tray,
		Placement: mygo.PlacementBottom,
		Width:     440,
		Height:    560,
		Focusable: true,
		Content:   mui.View(c.panel.View),
	})
	flyout.OnClose(func(*mygo.CloseEvent) {
		c.mu.Lock()
		if c.win == flyout {
			c.win = nil
		}
		c.mu.Unlock()
	})
	c.mu.Lock()
	c.win = flyout
	c.mu.Unlock()
}

func (c *controller) togglePanel() {
	c.mu.Lock()
	open := c.win != nil
	c.mu.Unlock()
	if open {
		c.hidePanel()
	} else {
		c.openPanel()
	}
}

func (c *controller) buildMenu() *mygo.Menu {
	openAtLogin := mygo.App.OpenAtLogin()
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Open Panel", Click: func(*mygo.MenuItem, *mygo.Window) { c.openPanel() }},
		{Label: "Refresh All", Click: func(*mygo.MenuItem, *mygo.Window) { go c.store.RefreshAll(c.ctx, c.panel.ActiveTab() == 2) }},
		{Label: "Doctor", Click: func(*mygo.MenuItem, *mygo.Window) { go c.store.RunDoctor(c.ctx) }},
		mygo.Separator(),
		{
			Label:   "Start at Login",
			Type:    mygo.MenuItemCheckbox,
			Checked: openAtLogin,
			Click: func(item *mygo.MenuItem, _ *mygo.Window) {
				next := !mygo.App.OpenAtLogin()
				if err := mygo.App.SetOpenAtLogin(next); err != nil {
					c.store.SetLastAction(fmt.Sprintf("Start at Login failed: %v", err))
					return
				}
				if runtime.GOOS == "linux" && c.tray != nil {
					c.tray.SetMenu(c.buildMenu())
				}
			},
		},
		mygo.Separator(),
		{Role: mygo.RoleQuit},
	})
}

func (c *controller) ready() {
	if !c.windowMode {
		tray, err := mygo.NewTray(mygo.TrayOptions{
			Icon:           trayui.TrayIconPNG(state.HealthOK, false),
			IconIsTemplate: runtime.GOOS == "darwin",
			ToolTip:        "mcptray",
		})
		if err != nil {
			log.Printf("tray unavailable (%v); falling back to --window mode", err)
			c.windowMode = true
		} else {
			c.tray = tray
			c.lastIcon = state.HealthOK
			if runtime.GOOS == "darwin" {
				mygo.Theme.OnUpdated(func() {
					if c.lastIcon == state.HealthError {
						tray.SetIcon(trayui.TrayIconPNG(c.lastIcon, mygo.Theme.IsDark()), false)
					}
				})
			}
			if runtime.GOOS == "linux" {
				// AppIndicator does not report primary clicks on Linux: open panel from menu.
				tray.SetMenu(c.buildMenu())
			} else {
				tray.OnClick(c.togglePanel)
				tray.OnRightClick(func() {
					c.hidePanel()
					tray.SetMenu(c.buildMenu())
					defer tray.SetMenu(nil)
					tray.PopUpMenu()
				})
			}
		}
	}

	if c.windowMode {
		c.openPanel()
	}

	c.stopWatch = c.store.StartWatchers(c.ctx, c.resolver.HomeDir)
	go c.store.RefreshAll(c.ctx, false)

	// Pure in-memory 60s TTL countdown & alert evaluation (zero subprocesses).
	go func() {
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-c.ctx.Done():
				return
			case <-ticker.C:
				c.store.Tick()
			}
		}
	}()

	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		c.cancel()
		if c.stopWatch != nil {
			c.stopWatch()
		}
		if c.tray != nil {
			c.tray.Destroy()
		}
	})
}

func main() {
	windowFlag := flag.Bool("window", false, "Open directly as a standard window (fallback for desktops without tray)")
	flag.Parse()

	mygo.App.SetName("mcptray")
	if !mygo.App.RequestSingleInstanceLock() {
		os.Exit(0)
	}

	ctrl := newController(*windowFlag)
	if !*windowFlag {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
		mygo.App.OnWindowAllClosed(func() {})
	}
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { ctrl.quitting = true })
	mygo.App.OnSecondInstance(func([]string, string) { ctrl.openPanel() })
	mygo.App.WhenReady(ctrl.ready)

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
