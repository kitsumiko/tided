package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/tided-io/tided/internal/policy"
)

type stringSliceFlag []string

func (s *stringSliceFlag) String() string { return strings.Join(*s, ",") }
func (s *stringSliceFlag) Set(v string) error {
	for _, part := range strings.Split(v, ",") {
		if p := strings.TrimSpace(part); p != "" {
			*s = append(*s, p)
		}
	}
	return nil
}

// featuresCommand implements `tided features [-project P] [-module M] [-graph PATH]`.
func featuresCommand(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("features", flag.ContinueOnError)
	project := fs.String("project", projectDefault(), "project name (empty for all projects)")
	module := fs.String("module", "", "optional module name within the project")
	graphPath := fs.String("graph", "", "optional graphula/v1 JSON graph to project feature keys for")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}

	var specs []policy.GraphSpec
	if strings.TrimSpace(*graphPath) != "" {
		spec, err := policy.LoadGraphSpec(*graphPath)
		if err != nil {
			return err
		}
		specs = append(specs, spec)
	}

	rows, err := policy.ExtractRows(*project, *module)
	if err != nil {
		return err
	}
	if len(specs) > 0 {
		for i, r := range rows {
			rows[i] = policy.ProjectRow(r, specs...)
		}
	}
	out, err := policy.MarshalJSONL(rows)
	if err != nil {
		return err
	}
	_, err = stdout.Write(out)
	return err
}

// gateCommand implements `tided gate -graph PATH [-input PATH|-] [-compare PATH] [-output ID]... [-drifted-only] [-project P] [-module M] [-bin PATH]`.
func gateCommand(args []string, stdout io.Writer) error {
	return gateCommandWithStdin(args, os.Stdin, stdout)
}

func gateCommandWithStdin(args []string, stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("gate", flag.ContinueOnError)
	project := fs.String("project", projectDefault(), "project name (empty for all projects)")
	module := fs.String("module", "", "optional module name within the project")
	inputPath := fs.String("input", "", "optional FeatureRow JSONL file path (or '-' for stdin, e.g. from `tided discover -features`)")
	graphPath := fs.String("graph", "", "path to a graphula/v1 JSON policy graph (required)")
	comparePath := fs.String("compare", "", "optional second graphula/v1 JSON graph for drift comparison")
	driftedOnly := fs.Bool("drifted-only", false, "when -compare is set, emit only records that drifted")
	binPath := fs.String("bin", "", "optional explicit path to an external graphula binary")
	var outputs stringSliceFlag
	fs.Var(&outputs, "output", "output node id to evaluate (repeatable or comma-separated)")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}
	if strings.TrimSpace(*graphPath) == "" {
		return errors.New("gate requires -graph <path>")
	}

	var rows []policy.FeatureRow
	var err error
	if in := strings.TrimSpace(*inputPath); in != "" {
		if in == "-" {
			rows, err = policy.ParseJSONL(stdin)
		} else {
			f, oerr := os.Open(in)
			if oerr != nil {
				return fmt.Errorf("open feature input %q: %w", in, oerr)
			}
			defer f.Close()
			rows, err = policy.ParseJSONL(f)
		}
	} else {
		rows, err = policy.ExtractRows(*project, *module)
	}
	if err != nil {
		return err
	}

	out, err := policy.RunBatch(context.Background(), policy.GateOptions{
		Binary:      *binPath,
		GraphPath:   *graphPath,
		ComparePath: *comparePath,
		Outputs:     outputs,
		DriftedOnly: *driftedOnly,
	}, rows)
	if err != nil {
		return err
	}
	_, err = stdout.Write(out)
	return err
}

func runFeaturesCLI(args []string) error {
	return featuresCommand(args, os.Stdout)
}

func runGateCLI(args []string) error {
	return gateCommand(args, os.Stdout)
}
