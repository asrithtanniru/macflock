// macflock: a batch inference queue for the idle Macs you already own.
package main

import (
	"fmt"
	"os"
)

var version = "0.3.0"

const usage = `macflock %s · your idle Macs, put to work

Start a pool (on one Mac):
  macflock server                       run the pool here; prints the join command
      --daemon                          run it in the background and start on login
      --stop                            stop the background pool

Join a Mac:
  macflock join <token>                 find the pool on this network and join
  macflock join <url> <token>           join a pool by address (e.g. over Tailscale)
      --daemon                          work in the background and start on login
      --name <name>                     how this Mac appears in the pool
  macflock run                          run the worker in the foreground
      --daemon | --stop                 start or stop it in the background (on macOS 15+
                                        the menu bar app is the reliable way: see README)
  macflock pause | resume               stop or restart pulling new work
  macflock leave                        stop the worker and leave the pool

Choose when a Mac works (applies within seconds, no restart):
  macflock config                       this Mac's settings and where each comes from
  macflock config set <setting> <value> this Mac only, e.g. battery-floor 30
  macflock config unset <setting|all>   follow the pool's default again
  macflock config --pool [set ...]      the pool's defaults for every Mac (on the host)
      settings: idle-minutes, charger-only, battery-floor, min-free-gb, pause-when-hot

Use the pool:
  macflock submit embed -m <model> -i file.jsonl      {"id","text"} per line
  macflock submit complete -m <model> -i file.jsonl   {"id","prompt"} per line
      --engine mlx                       run on Apple's MLX; -m is a Hugging Face id
      --system <text>  --max-tokens <n>  --temperature <t>  --chunk <n>  -o <out.jsonl>  --no-watch
      --json                             one JSON object instead of progress (scripts, agents)
  macflock status [job] [--json]        pool overview (Macs, engines, models), or one job's progress
  macflock result <job> -o out.jsonl    download a finished job (--json for a summary)
  macflock bench -m <model> -n <items>  measure the pool and print shareable numbers
      --engine mlx                       benchmark MLX text generation

  macflock doctor                       check what this Mac looks like to macflock
  macflock version
`

func main() {
	if len(os.Args) < 2 {
		fmt.Printf(usage, version)
		return
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "server":
		err = cmdServer(args)
	case "join":
		err = cmdJoin(args)
	case "run":
		err = cmdRun(args)
	case "submit":
		err = cmdSubmit(args)
	case "status":
		err = cmdStatus(args)
	case "result":
		err = cmdResult(args)
	case "bench":
		err = cmdBench(args)
	case "config":
		err = cmdConfig(args)
	case "leave":
		err = cmdLeave(args)
	case "pause":
		err = cmdPause(true)
	case "resume":
		err = cmdPause(false)
	case "doctor":
		err = cmdDoctor(args)
	case "version", "--version", "-v":
		fmt.Println("macflock", version)
	case "help", "--help", "-h":
		fmt.Printf(usage, version)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		fmt.Printf(usage, version)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, red("error: ")+err.Error())
		os.Exit(1)
	}
}
