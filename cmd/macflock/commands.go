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
	daemon := fs.Bool("daemon", false, "run the pool in the background and start it on login")
	stopIt := fs.Bool("stop", false, "stop a background pool on this Mac")
	parse(fs, args)

	if *stopIt {
		if removeAgent(serverLabel) {
			fmt.Printf("  %s pool stopped · jobs stay on disk for next time\n", green("✓"))
		} else {
			fmt.Println("  no background pool on this Mac (stop a foreground one with Ctrl+C)")
		}
		return nil
	}
	if *daemon {
		var rest []string // same flags, minus --daemon
		for _, a := range args {
			if a != "--daemon" && a != "-daemon" {
				rest = append(rest, a)
			}
		}
		if err := installAgent(serverLabel, "server.log", append([]string{"server"}, rest...)...); err != nil {
			return err
		}
		tok, _ := config.PoolToken(newToken)
		fmt.Printf("  %s pool running in the background · starts on login\n", green("✓"))
		fmt.Printf("  %s  macflock join %s\n", dim("join here  "), tok)
		fmt.Printf("  %s  %s\n", dim("logs       "), dim(config.LogDir()+"/server.log"))
		return nil
	}

	if *token == "" {
		t, err := config.PoolToken(newToken)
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
	if *token == config.SavedPoolToken() { // the menu bar app and `config --pool` find it here
		config.SaveLocalServer(config.LocalServer{Port: port, PID: os.Getpid()})
		defer config.ClearLocalServer()
	}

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

func newToken() string { b := make([]byte, 9); rand.Read(b); return hex.EncodeToString(b) }

// ---------- join / run / pause ----------

func cmdJoin(args []string) error {
	fs := flag.NewFlagSet("join", flag.ExitOnError)
	name := fs.String("name", "", "how this Mac appears in the pool")
	daemon := fs.Bool("daemon", false, "run in the background and start on login")
	force := fs.Bool("force", false, "save the pool even if it can't be reached right now")
	pos := parse(fs, args)

	var url, token string
	switch len(pos) {
	case 1:
		token = pos[0]
		fmt.Print(dim("  looking for a pool on this network… "))
		found := mac.DiscoverAll(3 * time.Second)
		for _, u := range found { // the one that accepts this token
			c := client.New(u, token)
			c.HTTP.Timeout = 3 * time.Second
			if _, err := c.Stats(); err == nil {
				url = u
				break
			}
		}
		switch {
		case url != "":
			fmt.Println(green("found ") + url)
		case len(found) > 0:
			fmt.Println()
			return fmt.Errorf("found %d pool(s) nearby, but none accepted that token. Check it, or pass the address: macflock join http://<pool-mac>:8000 %s", len(found), token)
		default:
			fmt.Println()
			return errors.New("no pool found nearby. Pass its address: macflock join http://<pool-mac>:8000 " + token)
		}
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
	case err != nil && !*force:
		return fmt.Errorf("can't reach a pool at %s (%v). Check the address, or save it anyway with --force", url, err)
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
	prev, _ := config.Load() // keep this Mac's own settings across pools
	if err := config.Save(config.Config{Server: url, Token: token, Name: *name, Gate: prev.Gate}); err != nil {
		return err
	}
	fmt.Printf("  %s joined as %s\n", green("✓"), bold(firstNonEmpty(*name, mac.ShortName())))
	if *daemon {
		if err := installAgent(workerLabel, "executor.log", "run"); err != nil {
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

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	daemon := fs.Bool("daemon", false, "work in the background and start on login")
	stopIt := fs.Bool("stop", false, "stop the background worker (this Mac stays in the pool)")
	parse(fs, args)
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	switch {
	case *stopIt:
		if removeAgent(workerLabel) {
			fmt.Printf("  %s worker stopped · start again with: macflock run --daemon\n", green("✓"))
		} else {
			fmt.Println("  no background worker on this Mac")
		}
		return nil
	case *daemon:
		if err := installAgent(workerLabel, "executor.log", "run"); err != nil {
			return err
		}
		fmt.Printf("  %s working for %s in the background · starts on login\n", green("✓"), cfg.Server)
		return nil
	}
	ctx, stop := signalCtx()
	defer stop()
	defer config.WritePID("worker")()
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
	maxTokens := fs.Int("max-tokens", 0, "cap each answer at this many tokens (complete jobs)")
	temperature := fs.Float64("temperature", -1, "sampling temperature, e.g. 0 for repeatable answers (complete jobs)")
	engine := fs.String("engine", "ollama", "ollama, or mlx for Apple's MLX (complete jobs; model is a Hugging Face id)")
	chunk := fs.Int("chunk", 0, "items per subtask (default 256 embed, 8 complete)")
	out := fs.String("o", "", "save results here when the job finishes")
	noWatch := fs.Bool("no-watch", false, "return right after submitting")
	asJSON := fs.Bool("json", false, "print one JSON object instead of progress (for scripts and agents)")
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
	opts := map[string]any{}
	if *maxTokens > 0 {
		opts["num_predict"] = *maxTokens
	}
	if *temperature >= 0 {
		opts["temperature"] = *temperature
	}
	if len(opts) > 0 {
		params["options"] = opts
	}
	res, err := p.Submit(api.SubmitJob{Kind: pos[0], Model: *model, Engine: *engine, Items: items, Params: params, ChunkSize: *chunk})
	if err != nil {
		return err
	}
	if *asJSON {
		return submitJSON(p, res, *noWatch, *out)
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

// submitJSON is submit for scripts and agents: no progress line, one JSON
// object on stdout. It waits for the job unless noWatch, and saves the
// results to out if given.
func submitJSON(p *client.Client, res api.SubmitResult, noWatch bool, out string) error {
	if noWatch {
		return printJSON(res)
	}
	var s api.JobStatus
	for {
		var err error
		if s, err = p.Job(res.JobID); err != nil {
			return err
		}
		if s.Finished {
			break
		}
		time.Sleep(time.Second)
	}
	v := jobJSON{JobStatus: s}
	if out != "" {
		sum, err := saveResults(p, res.JobID, out)
		if err != nil {
			return err
		}
		v.Output, v.Results, v.ItemErrors, v.SubtaskErrors = out, sum.items, sum.itemErrors, sum.subtaskErrors
	}
	return printJSON(v)
}

// jobJSON is a job's status plus, once saved, where its results went.
type jobJSON struct {
	api.JobStatus
	Output        string             `json:"output,omitempty"`
	Results       int                `json:"results,omitempty"`
	ItemErrors    int                `json:"item_errors,omitempty"`    // items that came back with an "error" field
	SubtaskErrors []api.SubtaskError `json:"subtask_errors,omitempty"` // chunks that failed outright
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// watch draws a live progress line until the job finishes.
func watch(p *client.Client, id string, nItems int, start time.Time) (api.JobStatus, error) {
	var last time.Time
	warned := false
	for {
		s, err := p.Job(id)
		if err != nil {
			return s, err
		}
		if s.NoTaker && !warned && time.Since(start) > 5*time.Second {
			warned = true
			hint := "pull it on a Mac: ollama pull " + s.Model
			if s.Engine == api.EngineMLX {
				hint = "install MLX on a Mac: uv tool install mlx-lm"
			}
			if tty {
				fmt.Print("\r\033[K")
			}
			fmt.Printf("  %s no Mac online can run %s yet · %s\n", red("!"), s.Model, hint)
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
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "print JSON: the Macs, their engines and models, and the queue")
	args = parse(fs, args)
	p, err := pool()
	if err != nil {
		return err
	}
	if len(args) == 1 {
		s, err := p.Job(args[0])
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(s)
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
	if *asJSON {
		return printJSON(st)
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
	asJSON := fs.Bool("json", false, "print a JSON summary instead of text")
	pos := parse(fs, args)
	if len(pos) != 1 {
		return errors.New("usage: macflock result <job> -o out.jsonl")
	}
	p, err := pool()
	if err != nil {
		return err
	}
	if *asJSON {
		sum, err := saveResults(p, pos[0], *out)
		if err != nil {
			return err
		}
		return printJSON(map[string]any{"job_id": pos[0], "output": *out, "results": sum.items,
			"item_errors": sum.itemErrors, "subtask_errors": sum.subtaskErrors})
	}
	return download(p, pos[0], *out)
}

type savedResults struct {
	items, itemErrors int
	subtaskErrors     []api.SubtaskError
}

// saveResults writes a job's results to path as JSONL, in input order, and
// counts what failed: whole chunks, and single items with an "error" field.
func saveResults(p *client.Client, id, path string) (savedResults, error) {
	var sum savedResults
	tmp, err := os.CreateTemp("", "macflock-result-*.json")
	if err != nil {
		return sum, err
	}
	defer os.Remove(tmp.Name())
	if err := p.Result(id, tmp); err != nil {
		return sum, err
	}
	tmp.Seek(0, 0)
	var r struct {
		Items  []json.RawMessage
		Errors []api.SubtaskError
	}
	if err := json.NewDecoder(tmp).Decode(&r); err != nil {
		return sum, err
	}
	f, err := os.Create(path)
	if err != nil {
		return sum, err
	}
	w := bufio.NewWriter(f)
	for _, it := range r.Items {
		var probe struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(it, &probe) == nil && probe.Error != "" {
			sum.itemErrors++
		}
		w.Write(it)
		w.WriteByte('\n')
	}
	if err := w.Flush(); err != nil {
		f.Close()
		return sum, err
	}
	if err := f.Close(); err != nil {
		return sum, err
	}
	sum.items, sum.subtaskErrors = len(r.Items), r.Errors
	return sum, nil
}

func download(p *client.Client, id, path string) error {
	sum, err := saveResults(p, id, path)
	if err != nil {
		return err
	}
	fmt.Printf("  %s wrote %s results → %s\n", green("✓"), fmtInt(sum.items), path)
	if sum.itemErrors > 0 {
		fmt.Printf("  %s %d item(s) came back with an error (see the \"error\" field)\n", orange("!"), sum.itemErrors)
	}
	if len(sum.subtaskErrors) > 0 {
		fmt.Printf("  %s %d subtask(s) failed: %v\n", red("!"), len(sum.subtaskErrors), sum.subtaskErrors)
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
	engine := fs.String("engine", "ollama", "ollama, or mlx (complete only)")
	parse(fs, args)
	modelSet := false
	fs.Visit(func(f *flag.Flag) { modelSet = modelSet || f.Name == "m" })
	if *engine == api.EngineMLX && !modelSet {
		*model, *kind = "mlx-community/Qwen2.5-1.5B-Instruct-4bit", "complete"
	}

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
		if *kind == "complete" {
			items[i] = api.Item{"id": i, "prompt": "Write one short sentence using these words: " + strings.Join(ws[:min(8, len(ws))], " ") + "\nSentence:"}
		} else {
			items[i] = api.Item{"id": i, "text": strings.Join(ws, " ")}
		}
	}
	var params map[string]any
	if *kind == "complete" {
		// Fixed-length, repeatable generations, so runs compare fairly.
		params = map[string]any{"options": map[string]any{"num_predict": 48, "temperature": 0, "seed": 7, "repeat_penalty": 1.15}}
	}
	fmt.Printf("  %s bench · %s × %s on %s (%s) · %d Mac(s) online\n", orange("●"), fmtInt(*n), *kind, *model, *engine, len(st.Executors))
	start := time.Now()
	res, err := p.Submit(api.SubmitJob{Kind: *kind, Model: *model, Engine: *engine, Items: items, Params: params, ChunkSize: *chunk})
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
	ok(true, "free memory", fmt.Sprintf("%.1f GB (macOS estimate) · %.1f GB (vm_stat pages)", free, mac.VMStatFreeGB()))
	if m := ollamaModels(); m == nil {
		ok(false, "ollama", "not running (brew install ollama && ollama serve)")
	} else {
		ok(len(m) > 0, "ollama", fmt.Sprintf("%d model(s) %s", len(m), strings.Join(m, ", ")))
	}
	if p := executor.MLXServerPath(); p != "" {
		ok(true, "mlx", "mlx-lm found · runs --engine mlx jobs (text generation)")
	} else {
		ok(true, "mlx", dim("optional, not installed (uv tool install mlx-lm)"))
	}
	_, dnssd := exec.LookPath("dns-sd")
	ok(dnssd == nil, "bonjour", map[bool]string{true: "available (join <token> finds pools nearby)", false: "dns-sd not found"}[dnssd == nil])
	ts := mac.TailscaleName()
	ok(ts != "", "tailscale", firstNonEmpty(ts, "not running (needed only for Macs on other networks)"))
	if cfg, err := config.Load(); err == nil {
		set := cfg.Settings()
		verdict := executor.Gate(set)
		ok(verdict == "", "worker gate", firstNonEmpty(verdict, "open: this Mac would pull work right now"))
		fmt.Printf("  %s %-14s %s\n", dim("·"), "settings", executor.Describe(set)+dim("   (macflock config)"))
		fmt.Printf("  %s %-14s %s\n", dim("·"), "pool", cfg.Server)
	} else {
		ok(false, "pool", "not joined yet")
	}
	fmt.Println()
	return nil
}
