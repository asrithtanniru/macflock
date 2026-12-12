package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/asrithtanniru/macflock/internal/api"
	"github.com/asrithtanniru/macflock/internal/client"
	"github.com/asrithtanniru/macflock/internal/config"
	"github.com/asrithtanniru/macflock/internal/executor"
	"github.com/asrithtanniru/macflock/internal/mac"
)

var settingLabels = map[string]string{
	"idle-minutes":   "start after idle (min)",
	"charger-only":   "only on the charger",
	"battery-floor":  "battery floor (%)",
	"min-free-gb":    "keep memory free (GB)",
	"pause-when-hot": "pause when hot",
}

// localPool is a client for the pool hosted on this Mac, if there is one.
func localPool() (*client.Client, bool) {
	ls, ok := hostedPool()
	tok := config.SavedPoolToken()
	if !ok || tok == "" {
		return nil, false
	}
	c := client.New("http://127.0.0.1:"+strconv.Itoa(ls.Port), tok)
	c.HTTP.Timeout = 3 * time.Second
	return c, true
}

// poolSettings fetches the pool's defaults (refreshing the cache), or falls
// back to the last copy the worker saw.
func poolSettings(cfg config.Config, joined bool) (api.Settings, bool) {
	var c *client.Client
	if lp, ok := localPool(); ok {
		c = lp
	} else if joined {
		c = client.New(cfg.Server, cfg.Token)
		c.HTTP.Timeout = 3 * time.Second
	}
	if c != nil {
		if s, err := c.Settings(); err == nil {
			config.SavePoolSettings(s)
			return s, true
		}
	}
	return config.PoolSettings(), false
}

// configView is `macflock config --json`, read by the menu bar app.
type configView struct {
	Joined          bool          `json:"joined"`
	Server          string        `json:"server,omitempty"`
	Name            string        `json:"name"`
	Effective       api.Settings  `json:"effective"`
	Pool            api.Settings  `json:"pool"`
	PoolLive        bool          `json:"pool_live"` // fetched just now, not from cache
	Overrides       api.Overrides `json:"overrides"`
	Gate            string        `json:"gate"` // "" when this Mac would take work now
	Hosting         bool          `json:"hosting"`
	HostPort        int           `json:"host_port,omitempty"`
	HostToken       string        `json:"host_token,omitempty"`
	WorkerInstalled bool          `json:"worker_installed"`
	WorkerRunning   bool          `json:"worker_running"` // a worker is running, from the app, Terminal or launchd
	ServerInstalled bool          `json:"server_installed"`
}

func cmdConfig(args []string) error {
	fs := flag.NewFlagSet("config", flag.ExitOnError)
	poolScope := fs.Bool("pool", false, "the pool's defaults for every Mac (change them on the Mac that hosts the pool)")
	asJSON := fs.Bool("json", false, "print everything as JSON")
	pos := parse(fs, args)

	cfg, err := config.Load()
	joined := err == nil
	if err != nil && !errors.Is(err, config.ErrNotJoined) {
		return err
	}

	if *asJSON {
		ps, live := poolSettings(cfg, joined)
		v := configView{Joined: joined, Server: cfg.Server, Name: firstNonEmpty(cfg.Name, mac.ShortName()),
			Pool: ps, PoolLive: live, Overrides: cfg.Overrides(), Effective: cfg.Overrides().Apply(ps)}
		v.Gate = executor.Gate(v.Effective)
		if ls, ok := hostedPool(); ok {
			v.Hosting, v.HostPort, v.HostToken = true, ls.Port, config.SavedPoolToken()
		}
		_, werr := os.Stat(agentPath(workerLabel))
		_, serr := os.Stat(agentPath(serverLabel))
		v.WorkerInstalled, v.ServerInstalled = werr == nil, serr == nil
		v.WorkerRunning = config.PIDAlive("worker")
		b, _ := json.MarshalIndent(v, "", "  ")
		fmt.Println(string(b))
		return nil
	}

	verb := ""
	if len(pos) > 0 {
		verb = pos[0]
	}
	switch {
	case *poolScope && verb == "":
		ps, live := poolSettings(cfg, joined)
		fmt.Println()
		fmt.Println("  " + bold("pool defaults") + dim(map[bool]string{true: "", false: "  (last known copy; pool not reachable)"}[live]))
		for _, k := range api.SettingKeys {
			fmt.Printf("  %-24s %s\n", settingLabels[k], bold(ps.Get(k)))
		}
		fmt.Println(dim("\n  change with:  macflock config --pool set <setting> <value>   (on the Mac that hosts the pool)"))
		fmt.Println()
		return nil

	case *poolScope && verb == "set":
		if len(pos) != 3 {
			return errors.New("usage: macflock config --pool set <setting> <value>")
		}
		lp, ok := localPool()
		if !ok {
			return errors.New("pool settings are changed on the Mac that hosts the pool; no pool is running on this Mac")
		}
		cur, err := lp.Settings()
		if err != nil {
			return err
		}
		if err := cur.Set(pos[1], pos[2]); err != nil {
			return err
		}
		saved, err := lp.SetSettings(cur)
		if err != nil {
			return err
		}
		config.SavePoolSettings(saved)
		fmt.Printf("  %s pool default %s = %s · every Mac picks it up within 30s (unless it set its own)\n",
			green("✓"), pos[1], bold(saved.Get(pos[1])))
		return nil

	case *poolScope:
		return errors.New("usage: macflock config --pool [set <setting> <value>]")

	case verb == "":
		ps, _ := poolSettings(cfg, joined)
		o := cfg.Overrides()
		eff := o.Apply(ps)
		fmt.Println()
		fmt.Println("  " + bold("this Mac's settings"))
		for _, k := range api.SettingKeys {
			src := dim("pool default")
			if o.Has(k) {
				src = orange("this Mac")
			}
			fmt.Printf("  %-24s %-6s %s\n", settingLabels[k], bold(eff.Get(k)), src)
		}
		if why := executor.Gate(eff); why != "" {
			fmt.Printf("\n  %s right now: standing by (%s)\n", dim("·"), why)
		} else {
			fmt.Printf("\n  %s right now: would take work\n", green("✓"))
		}
		fmt.Println(dim("\n  macflock config set <setting> <value>    this Mac only, e.g. battery-floor 30"))
		fmt.Println(dim("  macflock config unset <setting|all>      follow the pool again"))
		fmt.Println(dim("  settings: " + strings.Join(api.SettingKeys, ", ")))
		fmt.Println()
		return nil

	case verb == "set":
		if len(pos) != 3 {
			return errors.New("usage: macflock config set <setting> <value>")
		}
		o := cfg.Overrides()
		if err := o.Set(pos[1], pos[2]); err != nil {
			return err
		}
		ps, _ := poolSettings(cfg, joined)
		if err := o.Apply(ps).Validate(); err != nil {
			return err
		}
		cfg.Gate = &o
		if err := config.Save(cfg); err != nil {
			return err
		}
		fmt.Printf("  %s this Mac: %s = %s · applies within 10s\n", green("✓"), pos[1], bold(o.Apply(ps).Get(pos[1])))
		return nil

	case verb == "unset":
		if len(pos) != 2 {
			return errors.New("usage: macflock config unset <setting|all>")
		}
		o := cfg.Overrides()
		if err := o.Unset(pos[1]); err != nil {
			return err
		}
		cfg.Gate = &o
		if err := config.Save(cfg); err != nil {
			return err
		}
		fmt.Printf("  %s this Mac follows the pool for %s\n", green("✓"), pos[1])
		return nil
	}
	return errors.New("usage: macflock config [--pool] [set <setting> <value> | unset <setting|all>] [--json]")
}
