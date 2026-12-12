// Package mac reads machine state through macOS's own command-line tools, so
// the binary needs no cgo and no dependencies. On other systems every probe
// returns a neutral value, which keeps the server and tests portable.
package mac

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func run(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

var (
	reIdle  = regexp.MustCompile(`"HIDIdleTime"\s*=\s*(\d+)`)
	rePct   = regexp.MustCompile(`(\d+)%`)
	reSpeed = regexp.MustCompile(`CPU_Speed_Limit\s*=\s*(\d+)`)
	rePage  = regexp.MustCompile(`page size of (\d+) bytes`)
	reVM    = regexp.MustCompile(`^Pages (free|inactive|speculative|purgeable):\s+(\d+)\.`)
)

// IdleSeconds is the time since the last keyboard or mouse input (HIDIdleTime).
func IdleSeconds() float64 {
	m := reIdle.FindStringSubmatch(run("ioreg", "-c", "IOHIDSystem"))
	if m == nil {
		return 0
	}
	ns, _ := strconv.ParseFloat(m[1], 64)
	return ns / 1e9
}

// Power reports whether the Mac is on AC power and its battery percentage.
func Power() (onAC bool, percent int) {
	out := run("pmset", "-g", "batt")
	onAC, percent = strings.Contains(out, "AC Power"), 100
	if m := rePct.FindStringSubmatch(out); m != nil {
		percent, _ = strconv.Atoi(m[1])
	}
	return
}

// CPUSpeedLimit is 100 unless macOS is throttling for heat.
func CPUSpeedLimit() int {
	if m := reSpeed.FindStringSubmatch(run("pmset", "-g", "therm")); m != nil {
		v, _ := strconv.Atoi(m[1])
		return v
	}
	return 100
}

var rePressure = regexp.MustCompile(`free percentage:\s*(\d+)%`)

// FreeMemoryGB is memory a model could use without pushing the owner's apps
// out. It uses macOS's own estimate (memory_pressure's "free percentage",
// which counts reclaimable caches) and falls back to vm_stat page counts.
func FreeMemoryGB() float64 {
	if m := rePressure.FindStringSubmatch(run("memory_pressure")); m != nil {
		pct, _ := strconv.ParseFloat(m[1], 64)
		return pct / 100 * float64(RAMGB())
	}
	return VMStatFreeGB()
}

// VMStatFreeGB counts free + inactive + speculative + purgeable pages.
func VMStatFreeGB() float64 {
	out := run("vm_stat")
	page := 16384.0
	if m := rePage.FindStringSubmatch(out); m != nil {
		page, _ = strconv.ParseFloat(m[1], 64)
	}
	var pages float64
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		if m := reVM.FindStringSubmatch(sc.Text()); m != nil {
			v, _ := strconv.ParseFloat(m[2], 64)
			pages += v
		}
	}
	return pages * page / (1 << 30)
}

func Chip() string { return strings.TrimSpace(run("sysctl", "-n", "machdep.cpu.brand_string")) }

func RAMGB() int {
	b, _ := strconv.ParseFloat(strings.TrimSpace(run("sysctl", "-n", "hw.memsize")), 64)
	return int(b/(1<<30) + 0.5)
}

func OSVersion() string { return strings.TrimSpace(run("sw_vers", "-productVersion")) }

// LocalName is the Bonjour host name, e.g. "m5-air.local".
func LocalName() string {
	if n := strings.TrimSpace(run("scutil", "--get", "LocalHostName")); n != "" {
		return n + ".local"
	}
	h, _ := os.Hostname()
	return h
}

// ShortName is a friendly executor name, e.g. "m5-air".
func ShortName() string {
	if n := strings.TrimSpace(run("scutil", "--get", "LocalHostName")); n != "" {
		return strings.ToLower(n)
	}
	h, _ := os.Hostname()
	return strings.ToLower(strings.TrimSuffix(h, ".local"))
}

// TailscaleName returns this Mac's MagicDNS name if Tailscale is running.
func TailscaleName() string {
	for _, bin := range []string{"tailscale", "/Applications/Tailscale.app/Contents/MacOS/Tailscale"} {
		out := run(bin, "status", "--json")
		if out == "" {
			continue
		}
		var st struct {
			Self struct{ DNSName string }
		}
		if json.Unmarshal([]byte(out), &st) == nil && st.Self.DNSName != "" {
			return strings.TrimSuffix(st.Self.DNSName, ".")
		}
	}
	return ""
}

// ---------- Bonjour, via macOS's built-in dns-sd ----------

const serviceType = "_macflock._tcp"

// Advertise registers the pool on the local network until ctx ends.
// The token is never advertised: discovery finds the server, not the key.
func Advertise(ctx context.Context, port int) bool {
	if _, err := exec.LookPath("dns-sd"); err != nil {
		return false
	}
	cmd := exec.CommandContext(ctx, "dns-sd", "-R", "macflock pool", serviceType, "local", strconv.Itoa(port))
	return cmd.Start() == nil
}

var reBrowse = regexp.MustCompile(`\s(?:Add)\s+\d+\s+\d+\s+local\.\s+` + regexp.QuoteMeta(serviceType) + `\.\s+(.+)$`)
var reResolve = regexp.MustCompile(`can be reached at (\S+?)\.?:(\d+)`)

// Discover looks for a macflock pool on the local network and returns its URL.
// DiscoverAll lists every macflock pool advertised on this network, so a
// joining Mac can pick the one that accepts its token (there may be more than
// one, including a pool this Mac hosts itself).
func DiscoverAll(timeout time.Duration) []string {
	if _, err := exec.LookPath("dns-sd"); err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "dns-sd", "-B", serviceType, "local")
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil
	}
	var names []string
	seen := map[string]bool{}
	sc := bufio.NewScanner(out)
	for sc.Scan() { // runs until the timeout ends the browse
		if m := reBrowse.FindStringSubmatch(sc.Text()); m != nil {
			n := strings.TrimSpace(m[1])
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	cmd.Wait()
	var urls []string
	for _, n := range names {
		if m := reResolve.FindStringSubmatch(streamFirstLine(3*time.Second, reResolve, "dns-sd", "-L", n, serviceType, "local")); m != nil {
			urls = append(urls, "http://"+m[1]+":"+m[2])
		}
	}
	return urls
}

func Discover(timeout time.Duration) string {
	if _, err := exec.LookPath("dns-sd"); err != nil {
		return ""
	}
	name := streamFirst(timeout, reBrowse, "dns-sd", "-B", serviceType, "local")
	if name == "" {
		return ""
	}
	m := reResolve.FindStringSubmatch(streamFirstLine(timeout, reResolve, "dns-sd", "-L", name, serviceType, "local"))
	if m == nil {
		return ""
	}
	return "http://" + m[1] + ":" + m[2]
}

// dns-sd never exits on its own; read until a line matches, then stop it.
func streamFirstLine(timeout time.Duration, re *regexp.Regexp, name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return ""
	}
	defer cmd.Wait()
	defer cancel()
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		if re.MatchString(sc.Text()) {
			return sc.Text()
		}
	}
	return ""
}

func streamFirst(timeout time.Duration, re *regexp.Regexp, name string, args ...string) string {
	if m := re.FindStringSubmatch(streamFirstLine(timeout, re, name, args...)); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

// KeepAwake holds a "don't idle-sleep" assertion for as long as this process
// lives; the returned func releases it. Lid close still sleeps the Mac.
func KeepAwake() func() {
	cmd := exec.Command("caffeinate", "-i", "-w", strconv.Itoa(os.Getpid()))
	if cmd.Start() != nil {
		return func() {}
	}
	return func() { cmd.Process.Kill(); cmd.Wait() }
}
