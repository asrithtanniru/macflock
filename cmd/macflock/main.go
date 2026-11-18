// macflock: a batch inference queue for the idle Macs you already own.
package main

import (
	"fmt"
	"os"
)

var version = "0.2.0"

const usage = `macflock %s · your idle Macs, put to work

Start a pool (on one Mac):
  macflock server                       run the pool; prints the join command

Join a Mac:
  macflock join <token>                 find the pool on this network and join
  macflock join <url> <token>           join a pool by address (e.g. over Tailscale)
      --daemon                          run in the background and start on login
      --name <name>                     how this Mac appears in the pool
  macflock run                          run the worker in the foreground
  macflock pause | resume               stop or restart pulling new work

Use the pool:
  macflock submit embed -m <model> -i file.jsonl      {"id","text"} per line
  macflock submit complete -m <model> -i file.jsonl   {"id","prompt"} per line
      --system <text>  --chunk <n>  -o <out.jsonl>  --no-watch
  macflock status [job]                 pool overview, or one job's progress
  macflock result <job> -o out.jsonl    download a finished job
  macflock bench -m <model> -n <items>  measure the pool and print shareable numbers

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
