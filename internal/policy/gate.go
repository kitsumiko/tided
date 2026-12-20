package policy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/tided-io/tided/internal/netguard"
)

const (
	// MaxGateStdoutBytes caps stdout captured from an external graphula subprocess (4 MiB).
	MaxGateStdoutBytes = 4 << 20
	// MaxGateStderrBytes caps stderr captured from an external graphula subprocess (4 KiB).
	MaxGateStderrBytes = 4 << 10
	// DefaultGateTimeout bounds one graphula batch subprocess invocation.
	DefaultGateTimeout = 30 * time.Second
)

// ErrGraphulaNotInstalled is returned fail-closed when no operator-installed graphula binary is found.
var ErrGraphulaNotInstalled = errors.New("errored: graphula binary not installed")

type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if rem := l.max - l.buf.Len(); rem > 0 {
		if len(p) > rem {
			l.buf.Write(p[:rem])
		} else {
			l.buf.Write(p)
		}
	}
	return len(p), nil
}

func (l *limitedBuffer) String() string { return l.buf.String() }

// FindGraphula resolves an operator-installed graphula binary strictly via:
//  1. explicit path or PATH binary name (if non-empty)
//  2. $TIDED_GRAPHULA_BIN (setting "none" forces explicit fail-closed absence)
//  3. exec.LookPath("graphula") on PATH
func FindGraphula(explicit string) (string, error) {
	if s := strings.TrimSpace(explicit); s != "" {
		if strings.EqualFold(s, "none") {
			return "", ErrGraphulaNotInstalled
		}
		return resolveCandidate(s)
	}
	if env := strings.TrimSpace(os.Getenv("TIDED_GRAPHULA_BIN")); env != "" {
		if strings.EqualFold(env, "none") {
			return "", ErrGraphulaNotInstalled
		}
		return resolveCandidate(env)
	}
	p, err := exec.LookPath("graphula")
	if err != nil {
		return "", ErrGraphulaNotInstalled
	}
	return verifyExecutable(p)
}

func resolveCandidate(cand string) (string, error) {
	if p, err := exec.LookPath(cand); err == nil {
		return verifyExecutable(p)
	}
	return verifyExecutable(cand)
}

func verifyExecutable(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", ErrGraphulaNotInstalled
	}
	info, err := os.Stat(abs)
	if err != nil || info.IsDir() {
		return "", ErrGraphulaNotInstalled
	}
	if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
		return "", fmt.Errorf("errored: graphula binary %q is not executable", abs)
	}
	return abs, nil
}

// GateOptions configures an isolated `graphula batch` invocation.
type GateOptions struct {
	Binary      string
	GraphPath   string
	ComparePath string
	Outputs     []string
	DriftedOnly bool
	Timeout     time.Duration
}

// ParseJSONL decodes newline-delimited FeatureRow JSON records from r under a bounded 4 MiB ceiling.
// Blank lines are ignored; malformed JSON lines fail closed with the 1-based line number.
func ParseJSONL(r io.Reader) ([]FeatureRow, error) {
	raw, err := io.ReadAll(io.LimitReader(r, MaxGateStdoutBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read feature JSONL: %w", err)
	}
	if len(raw) > MaxGateStdoutBytes {
		return nil, fmt.Errorf("feature JSONL exceeds %d-byte ceiling", MaxGateStdoutBytes)
	}
	var rows []FeatureRow
	for idx, ln := range strings.Split(string(raw), "\n") {
		s := strings.TrimSpace(ln)
		if s == "" {
			continue
		}
		var row FeatureRow
		if err := json.Unmarshal([]byte(s), &row); err != nil {
			return nil, fmt.Errorf("feature JSONL line %d: %w", idx+1, err)
		}
		if strings.TrimSpace(row.ID) == "" {
			return nil, fmt.Errorf("feature JSONL line %d: missing id", idx+1)
		}
		if row.Circumstances == nil {
			row.Circumstances = map[string]string{}
		}
		if row.Params == nil {
			row.Params = map[string]*string{}
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, errors.New("feature JSONL input contains no rows")
	}
	return rows, nil
}

// RunBatch projects rows to the target graph's declared inputs and invokes an operator-installed
// external graphula binary inside a stripped-environment, temporary-workdir, bounded-pipe subprocess.
// Returns the verified JSON bytes emitted on stdout.
func RunBatch(ctx context.Context, opts GateOptions, rows []FeatureRow) ([]byte, error) {
	if strings.TrimSpace(opts.GraphPath) == "" {
		return nil, errors.New("graph path is required")
	}
	absGraph, err := filepath.Abs(opts.GraphPath)
	if err != nil {
		return nil, fmt.Errorf("resolve graph path: %w", err)
	}
	specA, err := LoadGraphSpec(absGraph)
	if err != nil {
		return nil, err
	}
	specs := []GraphSpec{specA}

	var absCompare string
	if strings.TrimSpace(opts.ComparePath) != "" {
		absCompare, err = filepath.Abs(opts.ComparePath)
		if err != nil {
			return nil, fmt.Errorf("resolve compare graph path: %w", err)
		}
		specB, err := LoadGraphSpec(absCompare)
		if err != nil {
			return nil, err
		}
		specs = append(specs, specB)
	}

	binPath, err := FindGraphula(opts.Binary)
	if err != nil {
		return nil, err
	}

	projected := make([]FeatureRow, len(rows))
	for i, r := range rows {
		projected[i] = ProjectRow(r, specs...)
	}
	inBytes, err := MarshalJSONL(projected)
	if err != nil {
		return nil, fmt.Errorf("encode policy features: %w", err)
	}

	tmpDir, err := os.MkdirTemp("", "tided-gate-*")
	if err != nil {
		return nil, fmt.Errorf("create gate sandbox dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultGateTimeout
	}
	gctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args := []string{"batch", absGraph, "--input", "-"}
	if absCompare != "" {
		args = append(args, "--compare", absCompare)
	}
	for _, outID := range opts.Outputs {
		if id := strings.TrimSpace(outID); id != "" {
			args = append(args, "--output", id)
		}
	}
	if opts.DriftedOnly {
		args = append(args, "--drifted-only")
	}
	args = append(args, "--json")

	cmd := exec.CommandContext(gctx, binPath, args...)
	cmd.Dir = tmpDir
	cmd.Env = sanitizedGateEnv(tmpDir)
	cmd.Stdin = bytes.NewReader(inBytes)
	netguard.ConfigureSubprocess(cmd)

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("gate stdout pipe: %w", err)
	}
	stderr := &limitedBuffer{max: MaxGateStderrBytes}
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start graphula process: %w", err)
	}

	outBytes, readErr := io.ReadAll(io.LimitReader(stdoutPipe, MaxGateStdoutBytes+1))
	exceeded := len(outBytes) > MaxGateStdoutBytes
	if exceeded {
		cancel()
		_ = stdoutPipe.Close()
	}
	waitErr := cmd.Wait()

	if exceeded {
		return nil, errors.New("graphula process exceeded output ceiling")
	}
	if readErr != nil {
		return nil, fmt.Errorf("read graphula output: %w", readErr)
	}
	if waitErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 240 {
			msg = msg[:240]
		}
		if msg != "" {
			return nil, fmt.Errorf("graphula batch failed (%v): %s", waitErr, msg)
		}
		return nil, fmt.Errorf("graphula batch failed: %w", waitErr)
	}
	if !json.Valid(outBytes) {
		return nil, errors.New("graphula process returned malformed JSON")
	}
	if len(outBytes) == 0 || outBytes[len(outBytes)-1] != '\n' {
		outBytes = append(outBytes, '\n')
	}
	return outBytes, nil
}

func sanitizedGateEnv(tmpDir string) []string {
	allow := []string{"PATH", "SYSTEMROOT", "WINDIR"}
	env := make([]string, 0, len(allow)+3)
	for _, k := range allow {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	env = append(env,
		"TMPDIR="+tmpDir,
		"TEMP="+tmpDir,
		"TMP="+tmpDir,
	)
	return env
}
