package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/tided-io/tided/internal/store"
	"github.com/tided-io/tided/internal/upkeep"
)

func upkeepCommand(args []string) error {
	if len(args) == 0 {
		return errors.New("use register, check, status, pause, resume or list")
	}
	op := args[0]
	fs := flag.NewFlagSet("upkeep "+op, flag.ContinueOnError)
	manifest := fs.String("manifest", "", "explicit connection.json path")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("unexpected upkeep argument")
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if op == "list" {
		jobs, err := upkeep.List(store.Root())
		if err != nil {
			return err
		}
		return enc.Encode(jobs)
	}
	if *manifest == "" {
		return errors.New("-manifest is required")
	}
	if op == "register" {
		if err := upkeep.Register(store.Root(), *manifest); err != nil {
			return err
		}
		status, checkErr := upkeep.Operate(*manifest, "check")
		if started, pid, err := ensureDaemon(""); err != nil {
			return err
		} else if started {
			fmt.Fprintf(os.Stderr, "daemon: started (pid %d, store %s)\n", pid, store.Root())
		}
		if err := enc.Encode(status); err != nil {
			return err
		}
		return checkErr
	}
	switch op {
	case "check", "status", "pause", "resume":
	default:
		return fmt.Errorf("unknown upkeep operation %q", op)
	}
	status, err := upkeep.Operate(*manifest, op)
	if status.Schema != "" {
		if e := enc.Encode(status); e != nil {
			return e
		}
	}
	return err
}
