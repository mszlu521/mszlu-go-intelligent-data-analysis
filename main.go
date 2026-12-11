package main

import (
	"flag"
	"fmt"
	"os"
)

// Commands register optional entry points; nil means the command is unavailable.
var serveCommand func(*Store, string, bool) error
var evaluateCommand func(*Store, string, bool) error
var snapshotCommand func(string, string, bool) error

func run(args []string) int {
	f := flag.NewFlagSet("knowdata", flag.ContinueOnError)
	command := f.String("command", "check", "init, check, serve, evaluate, snapshot, restore")
	home := f.String("home", "knowdata-data", "new synthetic course data directory")
	addr := f.String("addr", "127.0.0.1:8098", "loopback listener")
	live := f.Bool("live", false, "send synthetic questions and metric definitions to configured HTTPS provider; may cost money")
	cases := f.String("cases", "cases.v1.json", "versioned labelled dataset")
	backup := f.String("backup", "knowdata-backup", "snapshot path")
	if f.Parse(args) != nil || f.NArg() != 0 {
		return 2
	}
	var err error
	switch *command {
	case "init":
		err = Initialize(*home)
	case "snapshot", "restore":
		if snapshotCommand == nil {
			err = fmt.Errorf("continue to lesson8 for this command")
		} else {
			err = snapshotCommand(*home, *backup, *command == "restore")
		}
	case "check", "serve", "evaluate":
		var store *Store
		store, err = OpenStore(*home)
		if err == nil {
			defer store.Close()
			switch *command {
			case "check":
				fmt.Println("course databases ready")
			case "serve":
				if serveCommand == nil {
					err = fmt.Errorf("continue to lesson6 for HTTP")
				} else {
					err = serveCommand(store, *addr, *live)
				}
			case "evaluate":
				if evaluateCommand == nil {
					err = fmt.Errorf("continue to lesson7 for evaluation")
				} else {
					err = evaluateCommand(store, *cases, *live)
				}
			}
		}
	default:
		err = fmt.Errorf("unknown command")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		if errorCode(err) == "evaluation_failed" {
			return 1
		}
		return 2
	}
	return 0
}
func main() { os.Exit(run(os.Args[1:])) }
