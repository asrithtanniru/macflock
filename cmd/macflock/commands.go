package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"math"
	mrand "math/rand"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/asrithtanniru/macflock/internal/api"
	"github.com/asrithtanniru/macflock/internal/client"
	"github.com/asrithtanniru/macflock/internal/config"
	"github.com/asrithtanniru/macflock/internal/executor"
	"github.com/asrithtanniru/macflock/internal/mac"
	"github.com/asrithtanniru/macflock/internal/server"
	"github.com/asrithtanniru/macflock/internal/store"
)

// ---------- terminal styling ----------

var tty = func() bool { fi, err := os.Stdout.Stat(); return err == nil && fi.Mode()&os.ModeCharDevice != 0 }()

func paint(code, s string) string {
	if !tty {
		return s
	}
	return "\033[" + code + "m" + s + "\033[0m"
}
func bold(s string) string   { return paint("1", s) }
func dim(s string) string    { return paint("2", s) }
func orange(s string) string { return paint("38;5;208", s) }
func green(s string) string  { return paint("32", s) }
func red(s string) string    { return paint("31", s) }

// parse lets flags appear before or after positional arguments.
func parse(fs *flag.FlagSet, args []string) []string {
	var pos []string
	for {
		fs.Parse(args)
		args = fs.Args()
		if len(args) == 0 {
			return pos
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func signalCtx() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

func pool() (*client.Client, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	return client.New(cfg.Server, cfg.Token), nil
}

// ---------- server ----------

func cmdServer(args []string) error {
	fs := flag.NewFlagSet("server", flag.ExitOnError)
	addr := fs.String("addr", ":8000", "listen address")
	data := fs.String("data", config.DataDir(), "where the queue is stored")
	token := fs.String("token", os.Getenv("MACFLOCK_TOKEN"), "pool token (default: generated and saved)")
	noAnnounce := fs.Bool("no-announce", false, "don't advertise the pool on the local network")
	parse(fs, args)

	if *token == "" {
		t, err := config.PoolToken(func() string { b := make([]byte, 9); rand.Read(b); return hex.EncodeToString(b) })
		if err != nil {
			return err
		}
		*token = t
	}
	st, err := store.Open(*data)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ctx, stop := signalCtx()
	defer stop()

	logger := log.New(os.Stderr, dim("pool ")+" ", log.Ltime)
	srv := server.New(st, *token, logger)
	go srv.Watchdog(ctx)
	announced := !*noAnnounce && mac.Advertise(ctx, port)

	local, ts := mac.LocalName(), mac.TailscaleName()
	fmt.Println()
	fmt.Println("  " + orange("●") + " " + bold("macflock pool is up"))
	fmt.Println()
	fmt.Printf("  %s  http://%s:%d/?token=%s\n", dim("dashboard  "), local, port, *token)
	if announced {
		fmt.Printf("  %s  macflock join %s\n", dim("join here  "), *token)
	} else {
		fmt.Printf("  %s  macflock join http://%s:%d %s\n", dim("join here  "), local, port, *token)
	}
	if ts != "" {
		fmt.Printf("  %s  macflock join http://%s:%d %s\n", dim("join remote"), ts, port, *token)
	} else {
		fmt.Printf("  %s  %s\n", dim("join remote"), dim("install Tailscale to join from other networks"))
	}
	fmt.Println()

	hs := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sc, c := context.WithTimeout(context.Background(), 5*time.Second)
		defer c()
		hs.Shutdown(sc)
	}()
	if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// ---------- join / run / pause ----------

func cmdJoin(args []string) error {
	fs := flag.NewFlagSet("join", flag.ExitOnError)
	name := fs.String("name", "", "how this Mac appears in the pool")
	daemon := fs.Bool("daemon", false, "run in the background and start on login")
	pos := parse(fs, args)

	var url, token string
	switch len(pos) {
	case 1:
		token = pos[0]
		fmt.Print(dim("  looking for a pool on this network… "))
		url = mac.Discover(4 * time.Second)
		if url == "" {
			fmt.Println()
			return errors.New("no pool found nearby. Pass its address: macflock join http://<pool-mac>:8000 " + token)
		}
		fmt.Println(green("found ") + url)
	case 2:
		url, token = pos[0], pos[1]
		if !strings.HasPrefix(url, "http") {
			url = "http://" + url
		}
		if !strings.Contains(strings.TrimPrefix(strings.TrimPrefix(url, "http://"), "https://"), ":") {
			url += ":8000"
		}
	default:
		return errors.New("usage: macflock join <token>   or   macflock join <url> <token>")
	}

	stats, err := client.New(url, token).Stats()
	switch {
	case err != nil && strings.Contains(err.Error(), "token"):
		return errors.New("the pool rejected that token")
	case err != nil:
		fmt.Println("  " + orange("!") + " pool not reachable right now (" + err.Error() + "); saving anyway")
	default:
		fmt.Printf("  %s pool reachable · %d Mac(s) online\n", green("✓"), len(stats.Executors))
	}
	if models := ollamaModels(); models == nil {
		fmt.Println("  " + orange("!") + " Ollama isn't running. Install it and pull a model: ollama pull nomic-embed-text")
	} else {
		fmt.Printf("  %s Ollama running · %d model(s): %s\n", green("✓"), len(models), strings.Join(models, ", "))
	}
	if err := config.Save(config.Config{Server: url, Token: token, Name: *name}); err != nil {
		return err
	}
	fmt.Printf("  %s joined as %s\n", green("✓"), bold(firstNonEmpty(*name, mac.ShortName())))
	if *daemon {
		if err := installDaemon(); err != nil {
			return err
		}
		fmt.Printf("  %s running in the background · starts on login\n", green("✓"))
	} else {
		fmt.Println(dim("\n  start working with:  macflock run     (or join again with --daemon)"))
	}
	return nil
}

func ollamaModels() []string {
	host := firstNonEmpty(os.Getenv("OLLAMA_HOST"), "http://localhost:11434")
	if !strings.HasPrefix(host, "http") {
		host = "http://" + host
	}
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Get(host + "/api/tags")
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	var r struct{ Models []struct{ Name string } }
	json.NewDecoder(resp.Body).Decode(&r)
	names := []string{}
	for _, m := range r.Models {
		names = append(names, m.Name)
	}
	return names
}

const plist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>com.macflock.executor</string>
  <key>ProgramArguments</key><array><string>%s</string><string>run</string></array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>ProcessType</key><string>Background</string>
  <key>StandardOutPath</key><string>%s</string>
  <key>StandardErrorPath</key><string>%s</string>
  <key>EnvironmentVariables</key><dict><key>PATH</key><string>/usr/bin:/bin:/usr/sbin:/sbin:/opt/homebrew/bin:/usr/local/bin</string></dict>
</dict></plist>
`

func installDaemon() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, _ = filepath.EvalSymlinks(exe)
	home, _ := os.UserHomeDir()
	p := filepath.Join(home, "Library", "LaunchAgents", "com.macflock.executor.plist")
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.MkdirAll(config.LogDir(), 0o755)
	logf := filepath.Join(config.LogDir(), "executor.log")
	if err := os.WriteFile(p, []byte(fmt.Sprintf(plist, exe, logf, logf)), 0o644); err != nil {
		return err
	}
	domain := "gui/" + strconv.Itoa(os.Getuid())
	exec.Command("launchctl", "bootout", domain, p).Run() // fine if it wasn't loaded
	if out, err := exec.Command("launchctl", "bootstrap", domain, p).CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func cmdRun(args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signalCtx()
	defer stop()
	err = executor.New(cfg, log.New(os.Stderr, "", log.Ltime)).Run(ctx)
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func cmdPause(on bool) error {
	if err := config.SetPaused(on); err != nil {
		return err
	}
	if on {
		fmt.Println("paused · the current chunk finishes, then this Mac stops pulling work")
	} else {
		fmt.Println("resumed")
	}
	return nil
}

// ---------- submit / status / result ----------

func readJSONL(path string) ([]api.Item, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var items []api.Item
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var it api.Item
		if err := json.Unmarshal([]byte(line), &it); err != nil {
			return nil, fmt.Errorf("%s line %d: %v", path, n, err)
		}
		items = append(items, it)
	}
	return items, sc.Err()
}

func cmdSubmit(args []string) error {
	fs := flag.NewFlagSet("submit", flag.ExitOnError)
	model := fs.String("m", "", "model, e.g. nomic-embed-text")
	in := fs.String("i", "", "input JSONL file")
	system := fs.String("system", "", "system prompt (complete jobs)")
	chunk := fs.Int("chunk", 0, "items per subtask (default 256 embed, 8 complete)")
	out := fs.String("o", "", "save results here when the job finishes")
	noWatch := fs.Bool("no-watch", false, "return right after submitting")
	pos := parse(fs, args)
	if len(pos) != 1 || *model == "" || *in == "" {
		return errors.New("usage: macflock submit embed|complete -m <model> -i file.jsonl")
	}
	items, err := readJSONL(*in)
	if err != nil {
		return err
	}
	p, err := pool()
	if err != nil {
		return err
	}
	params := map[string]any{}
	if *system != "" {
		params["system"] = *system
	}
	res, err := p.Submit(api.SubmitJob{Kind: pos[0], Model: *model, Items: items, Params: params, ChunkSize: *chunk})
	if err != nil {
		return err
	}
	fmt.Printf("  %s job %s · %d items → %d subtasks\n", orange("●"), bold(res.JobID), len(items), res.Subtasks)
	if *noWatch {
		return nil
	}
	final, err := watch(p, res.JobID, len(items), time.Now())
	if err != nil {
		return err
	}
	if *out != "" {
		return download(p, res.JobID, *out)
	}
	if final.Failed == 0 {
		fmt.Println(dim("  fetch with: macflock result " + res.JobID + " -o out.jsonl"))
	}
	return nil
}

// watch draws a live progress line until the job finishes.
func watch(p *client.Client, id string, nItems int, start time.Time) (api.JobStatus, error) {
	var last time.Time
	for {
		s, err := p.Job(id)
		if err != nil {
			return s, err
		}
		el := time.Since(start).Seconds()
		doneItems := float64(nItems) * float64(s.Done) / float64(max(1, s.Subtasks))
		rate := doneItems / math.Max(el, 0.001)
		eta := "—"
		if rate > 0 && !s.Finished {
			eta = (time.Duration((float64(nItems)-doneItems)/rate) * time.Second).Round(time.Second).String()
		}
		line := fmt.Sprintf("  %s %3d/%-3d  %s items/s  eta %-6s %s", bar(s.Done, s.Subtasks, 24), s.Done, s.Subtasks,
			fmtInt(int(rate)), eta, dim(byMac(s.ByExecutor)))
		if tty {
			fmt.Print("\r\033[K" + line)
		} else if time.Since(last) > 10*time.Second || s.Finished {
			fmt.Println(line)
			last = time.Now()
		}
		if s.Finished {
			if tty {
				fmt.Println()
			}
			if s.Failed > 0 {
				fmt.Printf("  %s %d subtask(s) failed · see: macflock status %s\n", red("!"), s.Failed, id)
			} else {
				fmt.Printf("  %s finished in %s\n", green("✓"), time.Since(start).Round(100*time.Millisecond))
			}
			return s, nil
		}
		time.Sleep(time.Second)
	}
}

func bar(done, total, width int) string {
	n := width * done / max(1, total)
	return orange(strings.Repeat("━", n)) + dim(strings.Repeat("─", width-n))
}

func byMac(m map[string]int) string {
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	var parts []string
	for _, n := range names {
		parts = append(parts, fmt.Sprintf("%s:%d", n, m[n]))
	}
	return strings.Join(parts, " ")
}

func fmtInt(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func cmdStatus(args []string) error {
	p, err := pool()
	if err != nil {
		return err
	}
	if len(args) == 1 {
		s, err := p.Job(args[0])
		if err != nil {
			return err
		}
		fmt.Printf("  job %s · %s · %s · %d items\n", bold(s.JobID), s.Kind, s.Model, s.NItems)
		fmt.Printf("  %s %d/%d done · %d running · %d queued · %d failed\n", bar(s.Done, s.Subtasks, 24), s.Done, s.Subtasks, s.Running, s.Queued, s.Failed)
		if len(s.ByExecutor) > 0 {
			fmt.Println("  " + dim(byMac(s.ByExecutor)))
		}
		return nil
	}
	st, err := p.Stats()
	if err != nil {
		return err
	}
	fmt.Printf("  %s %d running · %d queued · %d done · %d failed\n", orange("●"), st.Subtasks.Running, st.Subtasks.Queued, st.Subtasks.Done, st.Subtasks.Failed)
	for _, e := range st.Executors {
		state := green("idle")
		if e.Busy {
			state = orange("working")
		} else if strings.HasPrefix(e.Info.State, "standing by") {
			state = dim(e.Info.State)
		}
		fmt.Printf("    %-16s %-30s %5.1f GB free  %s\n", e.Name, e.Info.Chip, e.Info.FreeGB, state)
	}
	if len(st.Executors) == 0 {
		fmt.Println(dim("    no Macs online · join one with: macflock join <token>"))
	}
	return nil
}

func cmdResult(args []string) error {
	fs := flag.NewFlagSet("result", flag.ExitOnError)
	out := fs.String("o", "result.jsonl", "output file")
	pos := parse(fs, args)
	if len(pos) != 1 {
		return errors.New("usage: macflock result <job> -o out.jsonl")
	}
	p, err := pool()
	if err != nil {
		return err
	}
	return download(p, pos[0], *out)
}

func download(p *client.Client, id, path string) error {
	tmp, err := os.CreateTemp("", "macflock-result-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := p.Result(id, tmp); err != nil {
		return err
	}
	tmp.Seek(0, 0)
	var r struct {
		Items  []json.RawMessage
		Errors []api.SubtaskError
	}
	if err := json.NewDecoder(tmp).Decode(&r); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	for _, it := range r.Items {
		w.Write(it)
		w.WriteByte('\n')
	}
	if err := w.Flush(); err != nil {
		return err
	}
	f.Close()
	fmt.Printf("  %s wrote %s results → %s\n", green("✓"), fmtInt(len(r.Items)), path)
	if len(r.Errors) > 0 {
		fmt.Printf("  %s %d subtask(s) failed: %v\n", red("!"), len(r.Errors), r.Errors)
	}
	return nil
}

// ---------- bench ----------

var words = strings.Fields(`the a pool of idle macs pulls work from a queue while nobody is using them
lease heartbeat embedding model memory unified apple silicon batch inference throughput latency
document chunk retrieval index search vector query answer summary ticket label dataset synthetic`)

func cmdBench(args []string) error {
	fs := flag.NewFlagSet("bench", flag.ExitOnError)
	model := fs.String("m", "nomic-embed-text", "model to benchmark")
	n := fs.Int("n", 2000, "number of items")
	kind := fs.String("kind", "embed", "embed or complete")
	chunk := fs.Int("chunk", 0, "items per subtask")
	length := fs.Int("words", 60, "words per synthetic item")
	jsonOut := fs.String("json", "", "also save the numbers to this file")
	parse(fs, args)

	p, err := pool()
	if err != nil {
		return err
	}
	st, err := p.Stats()
	if err != nil {
		return err
	}
	r := mrand.New(mrand.NewSource(42)) // same synthetic input every run
	items := make([]api.Item, *n)
	for i := range items {
		ws := make([]string, *length)
		for k := range ws {
			ws[k] = words[r.Intn(len(words))]
		}
		key := "text"
		if *kind == "complete" {
			key = "prompt"
		}
		items[i] = api.Item{"id": i, key: strings.Join(ws, " ")}
	}
	fmt.Printf("  %s bench · %s × %s on %s · %d Mac(s) online\n", orange("●"), fmtInt(*n), *kind, *model, len(st.Executors))
	start := time.Now()
	res, err := p.Submit(api.SubmitJob{Kind: *kind, Model: *model, Items: items, ChunkSize: *chunk})
	if err != nil {
		return err
	}
	final, err := watch(p, res.JobID, *n, start)
	if err != nil {
		return err
	}
	wall := time.Since(start)
	rate := float64(*n) / wall.Seconds()

	fmt.Println()
	fmt.Printf("  %s  %s\n", dim("throughput"), bold(fmtInt(int(rate))+" items/s"))
	fmt.Printf("  %s  %s\n", dim("wall time "), wall.Round(100*time.Millisecond))
	names := make([]string, 0, len(final.ByExecutor))
	for k := range final.ByExecutor {
		names = append(names, k)
	}
	sort.Slice(names, func(a, b int) bool { return final.ByExecutor[names[a]] > final.ByExecutor[names[b]] })
	chips := map[string]string{}
	for _, e := range st.Executors {
		chips[e.Name] = e.Info.Chip
	}
	for _, name := range names {
		c := final.ByExecutor[name]
		share := float64(c) / float64(max(1, final.Done))
		fmt.Printf("  %-14s %s %3.0f%%  %s\n", name, bar(int(share*100), 100, 20), share*100, dim(chips[name]))
	}
	fmt.Println()
	fmt.Println(dim("  " + fmt.Sprintf("macflock: %s %s on %d Mac(s) in %s · %s items/s",
		fmtInt(*n), *kind, len(names), wall.Round(100*time.Millisecond), fmtInt(int(rate)))))

	if *jsonOut != "" {
		rec := map[string]any{"model": *model, "kind": *kind, "items": *n, "macs": len(names),
			"wall_seconds": wall.Seconds(), "items_per_second": rate, "by_mac": final.ByExecutor,
			"chips": chips, "at": time.Now().Format(time.RFC3339)}
		b, _ := json.MarshalIndent(rec, "", "  ")
		return os.WriteFile(*jsonOut, b, 0o644)
	}
	return nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// ---------- doctor ----------

// cmdDoctor prints everything the worker's gate and the pool rely on, so a
// new user (or a bug report) can see at a glance what macflock sees.
func cmdDoctor(args []string) error {
	ok := func(good bool, label, value string) {
		mark := green("✓")
		if !good {
			mark = orange("!")
		}
		fmt.Printf("  %s %-14s %s\n", mark, label, value)
	}
	onAC, pct := mac.Power()
	idle, free, limit := mac.IdleSeconds(), mac.FreeMemoryGB(), mac.CPUSpeedLimit()
	fmt.Println()
	ok(mac.Chip() != "", "chip", fmt.Sprintf("%s · %d GB · macOS %s", mac.Chip(), mac.RAMGB(), mac.OSVersion()))
	ok(true, "idle", fmt.Sprintf("%.0fs since last keyboard or mouse input", idle))
	ok(onAC, "power", map[bool]string{true: "on AC", false: "on battery"}[onAC]+fmt.Sprintf(" · %d%%", pct))
	ok(limit >= 80, "heat", fmt.Sprintf("CPU speed limit %d%%", limit))
	ok(free >= 6, "free memory", fmt.Sprintf("%.1f GB (macOS estimate) · %.1f GB (vm_stat pages)", free, mac.VMStatFreeGB()))
	if m := ollamaModels(); m == nil {
		ok(false, "ollama", "not running (brew install ollama && ollama serve)")
	} else {
		ok(len(m) > 0, "ollama", fmt.Sprintf("%d model(s) %s", len(m), strings.Join(m, ", ")))
	}
	_, dnssd := exec.LookPath("dns-sd")
	ok(dnssd == nil, "bonjour", map[bool]string{true: "available (join <token> finds pools nearby)", false: "dns-sd not found"}[dnssd == nil])
	ts := mac.TailscaleName()
	ok(ts != "", "tailscale", firstNonEmpty(ts, "not running (needed only for Macs on other networks)"))
	if cfg, err := config.Load(); err == nil {
		g := cfg.GateSettings()
		verdict := executor.Gate(g)
		ok(verdict == "", "worker gate", firstNonEmpty(verdict, "open: this Mac would pull work right now"))
		fmt.Printf("  %s %-14s %s\n", dim("·"), "pool", cfg.Server)
	} else {
		ok(false, "pool", "not joined yet")
	}
	fmt.Println()
	return nil
}
