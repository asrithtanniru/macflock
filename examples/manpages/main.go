// Command manpages is a real workload for a macflock pool, built from the
// manual pages every Mac already has. No downloads, no datasets.
//
//	go run ./examples/manpages corpus              # man pages -> docs.jsonl + prompts.jsonl
//	macflock submit embed -m nomic-embed-text -i docs.jsonl -o embeddings.json
//	go run ./examples/manpages search "find big files eating my disk"
//	macflock submit complete -m qwen2.5:1.5b -i prompts.jsonl -max-tokens 60 -o summaries.json
//	go run ./examples/manpages sheet               # -> cheatsheet.md
//
// The embed job turns the pages into a semantic search index; the complete
// job writes a one-line, plain-English cheat sheet for every command.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type doc struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Text string `json:"text"`
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "corpus":
		err = cmdCorpus(os.Args[2:])
	case "search":
		err = cmdSearch(os.Args[2:])
	case "sheet":
		err = cmdSheet(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: manpages corpus | search <query> | sheet")
	os.Exit(2)
}

// corpus renders man pages (user commands by default) to plain text and keeps the
// NAME and DESCRIPTION parts, which is what a person would search for.
func cmdCorpus(args []string) error {
	fs := flag.NewFlagSet("corpus", flag.ExitOnError)
	limit := fs.Int("n", 0, "at most this many pages (0 = all)")
	chars := fs.Int("chars", 1500, "characters kept per page")
	sections := fs.String("sections", "18", "man sections to include (1 user commands, 8 admin tools)")
	daemons := fs.Bool("daemons", false, "keep background daemons and agents nobody runs by hand")
	fs.Parse(args)

	var pages []string
	for _, sec := range *sections {
		m, _ := filepath.Glob(filepath.Join("/usr/share/man", "man"+string(sec), "*."+string(sec)+"*"))
		pages = append(pages, m...)
	}
	sort.Strings(pages)
	seen := map[string]bool{}
	var names []string
	for _, p := range pages {
		base := filepath.Base(p)
		base = strings.TrimSuffix(base, ".gz")
		name := strings.TrimSuffix(base, filepath.Ext(base))
		if name == "" || seen[name] || !plainName(name) {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	if *limit > 0 && len(names) > *limit {
		names = names[:*limit]
	}
	fmt.Printf("rendering %d man pages…\n", len(names))

	start := time.Now()
	texts := make([]string, len(names))
	var wg sync.WaitGroup
	jobs := make(chan int)
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				texts[i] = render(names[i], *chars)
			}
		}()
	}
	for i := range names {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	var docs []doc
	for i, t := range texts {
		if len(t) < 80 { // empty or stub pages make poor search results
			continue
		}
		if !*daemons && isDaemon(names[i], t) {
			continue
		}
		docs = append(docs, doc{ID: len(docs), Name: names[i], Text: t})
	}

	df, err := os.Create("docs.jsonl")
	if err != nil {
		return err
	}
	pf, err := os.Create("prompts.jsonl")
	if err != nil {
		return err
	}
	dw, pw := bufio.NewWriter(df), bufio.NewWriter(pf)
	de, pe := json.NewEncoder(dw), json.NewEncoder(pw)
	for _, d := range docs {
		// nomic-embed-text expects these task prefixes.
		de.Encode(map[string]any{"id": d.ID, "text": "search_document: " + d.Name + ": " + d.Text})
		pe.Encode(map[string]any{"id": d.ID, "prompt": fmt.Sprintf(
			"Here is part of the manual for the macOS command `%s`:\n\n%s\n\n"+
				"In one short plain-English sentence, what is `%s` for? Answer with the sentence only.",
			d.Name, d.Text, d.Name)})
	}
	dw.Flush()
	pw.Flush()
	df.Close()
	pf.Close()

	b, _ := json.Marshal(docs)
	if err := os.WriteFile("corpus.json", b, 0o644); err != nil {
		return err
	}
	fmt.Printf("%d pages in %s -> docs.jsonl (embed), prompts.jsonl (complete), corpus.json\n",
		len(docs), time.Since(start).Round(100*time.Millisecond))
	return nil
}

// isDaemon spots background services (NetAuthSysAgent, appsleepd, …): they
// share words like "network" or "sleep" with real commands and crowd them
// out of search results.
func isDaemon(name, text string) bool {
	n := strings.ToLower(name)
	if strings.HasSuffix(n, "agent") || strings.HasSuffix(n, "helper") {
		return true
	}
	head := strings.ToLower(text)
	if len(head) > 160 {
		head = head[:160]
	}
	return strings.Contains(head, "daemon") || strings.Contains(head, " agent")
}

// plainName skips template leftovers such as "@TSET@".
func plainName(n string) bool {
	for _, r := range n {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_.+", r)) {
			return false
		}
	}
	return true
}

func render(name string, limit int) string {
	cmd := exec.Command("man", name)
	cmd.Env = append(os.Environ(), "MANPAGER=cat", "PAGER=cat", "MANWIDTH=100")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	lines := strings.Split(stripOverstrike(string(out)), "\n")

	var keep []string
	section := ""
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t != "" && l == strings.TrimLeft(l, " \t") && strings.ToUpper(t) == t {
			section = t
			continue
		}
		if section == "NAME" || section == "DESCRIPTION" {
			if t != "" {
				keep = append(keep, t)
			}
		}
	}
	s := strings.Join(keep, " ")
	if len(s) > limit {
		s = s[:limit]
		if i := strings.LastIndexByte(s, ' '); i > limit/2 {
			s = s[:i]
		}
	}
	return s
}

// stripOverstrike removes the "x\bx" bold and "_\bx" underline sequences man uses.
func stripOverstrike(s string) string {
	var b strings.Builder
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		if i+1 < len(r) && r[i+1] == '\b' {
			continue
		}
		if r[i] == '\b' {
			continue
		}
		b.WriteRune(r[i])
	}
	return b.String()
}

type resultFile struct {
	Items  []map[string]any `json:"items"`
	Errors []any            `json:"errors"`
}

func loadCorpus() (map[string]doc, error) {
	b, err := os.ReadFile("corpus.json")
	if err != nil {
		return nil, fmt.Errorf("%w (run: manpages corpus)", err)
	}
	var docs []doc
	if err := json.Unmarshal(b, &docs); err != nil {
		return nil, err
	}
	m := make(map[string]doc, len(docs))
	for _, d := range docs {
		m[fmt.Sprint(d.ID)] = d
	}
	return m, nil
}

// loadResult reads a job's results: the JSONL that `macflock submit -o` and
// `macflock result -o` write (one item per line), or the server's raw
// {"items":[...],"errors":[...]} object.
func loadResult(path string) (resultFile, error) {
	var r resultFile
	b, err := os.ReadFile(path)
	if err != nil {
		return r, fmt.Errorf("%w (fetch it with: macflock result <job> -o %s)", err, path)
	}
	if t := bytes.TrimSpace(b); len(t) > 0 && t[0] == '{' && bytes.HasPrefix(bytes.TrimLeft(t[1:], " \n\t"), []byte(`"items"`)) {
		return r, json.Unmarshal(t, &r)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	for {
		var it map[string]any
		if err := dec.Decode(&it); err == io.EOF {
			return r, nil
		} else if err != nil {
			return r, err
		}
		r.Items = append(r.Items, it)
	}
}

// search embeds the query on this Mac and ranks every page by cosine similarity.
func cmdSearch(args []string) error {
	fs := flag.NewFlagSet("search", flag.ExitOnError)
	emb := fs.String("e", "embeddings.json", "embed job result")
	k := fs.Int("k", 5, "results to show")
	model := fs.String("m", "nomic-embed-text", "embedding model (must match the job)")
	fs.Parse(args)
	query := strings.Join(fs.Args(), " ")
	if query == "" {
		return errors.New(`usage: manpages search "what you want to do"`)
	}
	docs, err := loadCorpus()
	if err != nil {
		return err
	}
	res, err := loadResult(*emb)
	if err != nil {
		return err
	}

	q, err := embedQuery(*model, "search_query: "+query)
	if err != nil {
		return err
	}
	type hit struct {
		name, text string
		score      float64
	}
	var hits []hit
	for _, it := range res.Items {
		raw, _ := it["embedding"].([]any)
		v := make([]float64, len(raw))
		for i, x := range raw {
			v[i], _ = x.(float64)
		}
		d := docs[fmt.Sprint(it["id"])]
		hits = append(hits, hit{d.Name, d.Text, cosine(q, v)})
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	fmt.Printf("\n  %q  (%d pages searched)\n\n", query, len(hits))
	for i := 0; i < *k && i < len(hits); i++ {
		h := hits[i]
		snip := h.text
		if len(snip) > 110 {
			snip = snip[:110] + "…"
		}
		fmt.Printf("  %.3f  %-16s %s\n", h.score, h.name, snip)
	}
	fmt.Println()
	return nil
}

func embedQuery(model, text string) ([]float64, error) {
	body, _ := json.Marshal(map[string]any{"model": model, "input": []string{text}})
	resp, err := http.Post("http://127.0.0.1:11434/api/embed", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("ollama: %w", err)
	}
	defer resp.Body.Close()
	var r struct {
		Embeddings [][]float64 `json:"embeddings"`
		Error      string      `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	if r.Error != "" || len(r.Embeddings) == 0 {
		return nil, fmt.Errorf("ollama: %s", r.Error)
	}
	return r.Embeddings[0], nil
}

func cosine(a, b []float64) float64 {
	if len(a) != len(b) {
		return -1
	}
	var dot, na, nb float64
	for i := range a {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	return dot / (math.Sqrt(na)*math.Sqrt(nb) + 1e-12)
}

// sheet turns the complete job's answers into a Markdown cheat sheet.
func cmdSheet(args []string) error {
	fs := flag.NewFlagSet("sheet", flag.ExitOnError)
	in := fs.String("s", "summaries.json", "complete job result")
	out := fs.String("o", "cheatsheet.md", "output file")
	fs.Parse(args)
	docs, err := loadCorpus()
	if err != nil {
		return err
	}
	res, err := loadResult(*in)
	if err != nil {
		return err
	}
	type row struct{ name, line string }
	var rows []row
	failed := 0
	for _, it := range res.Items {
		d := docs[fmt.Sprint(it["id"])]
		line, _ := it["response"].(string)
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			failed++
			continue
		}
		rows = append(rows, row{d.Name, line})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].name < rows[j].name })
	var b strings.Builder
	fmt.Fprintf(&b, "# macOS command cheat sheet\n\nWritten by a pool of Macs running macflock: %d commands, one line each.\n\n", len(rows))
	b.WriteString("| Command | What it's for |\n|---|---|\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "| `%s` | %s |\n", r.name, strings.ReplaceAll(r.line, "|", `\|`))
	}
	if err := os.WriteFile(*out, []byte(b.String()), 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d commands (%d without an answer)\n", *out, len(rows), failed+len(res.Errors))
	return nil
}
