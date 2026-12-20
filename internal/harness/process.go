package harness

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// DefaultTimeout is how long a program may run before it is killed and its
// case fails.
const DefaultTimeout = 10 * time.Second

// NodeMajor is the Node.js major version that the reference runs need.
const NodeMajor = 26

// buildSlots bounds the number of compilations that run at once. Go builds
// are heavy, and the emitter's go/types self-check is serialized anyway, so
// running every parallel case's build at the same time gains nothing.
var buildSlots = make(chan struct{}, max(1, runtime.GOMAXPROCS(0)/2))

// withBuildSlot runs f while holding one of the build slots.
func withBuildSlot(ctx context.Context, f func()) error {
	select {
	case buildSlots <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-buildSlots }()
	f()
	return nil
}

// runProgram runs name with args in dir, with no standard input, and returns
// what it did. A program still running after timeout is killed, and its
// Outcome says so. The error is for a program that cannot be started.
func runProgram(ctx context.Context, timeout time.Duration, dir, name string, args ...string) (*Outcome, error) {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = programEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// If the program leaves a child holding its output open, stop waiting
	// for the output soon after the program itself is gone.
	cmd.WaitDelay = time.Second
	start := time.Now()
	err := cmd.Run()
	out := &Outcome{Stdout: stdout.String(), Stderr: stderr.String(), Duration: time.Since(start)}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		out.TimedOut = true
		out.ExitCode = -1
		return out, nil
	}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		out.ExitCode = exit.ExitCode()
		if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			out.ExitCode = 128 + int(ws.Signal())
		}
	case errors.Is(err, exec.ErrWaitDelay):
		// The program exited; something it started kept the output open.
		out.ExitCode = cmd.ProcessState.ExitCode()
	default:
		return nil, fmt.Errorf("running %s: %w", name, err)
	}
	return out, nil
}

// programEnv is the environment of the programs under test: the test's own,
// without variables that would change how Node.js runs a program.
func programEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "NODE_OPTIONS=") || strings.HasPrefix(kv, "NODE_PATH=") {
			continue
		}
		env = append(env, kv)
	}
	return env
}

var nodeVersion = regexp.MustCompile(`^v(\d+)\.\d+\.\d+`)

// CheckNode runs `node --version` with the given command (empty means
// "node" on PATH) and returns the version it reports. It is an error if node
// cannot be run or is not major version NodeMajor; the error says what to
// install.
func CheckNode(ctx context.Context, node string) (string, error) {
	if node == "" {
		node = "node"
	}
	path, err := exec.LookPath(node)
	if err != nil {
		return "", fmt.Errorf("the differential tests need Node.js %d, but %q was not found: %v (install Node.js %d, or pass -node <path>)", NodeMajor, node, err, NodeMajor)
	}
	ctx, cancel := context.WithTimeout(ctx, DefaultTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("the differential tests need Node.js %d, but `%s --version` failed: %v", NodeMajor, path, err)
	}
	version := strings.TrimSpace(string(out))
	m := nodeVersion.FindStringSubmatch(version)
	if m == nil {
		return version, fmt.Errorf("the differential tests need Node.js %d, but `%s --version` printed %q, which is not a Node.js version", NodeMajor, path, version)
	}
	if major, _ := strconv.Atoi(m[1]); major != NodeMajor {
		return version, fmt.Errorf("the differential tests need Node.js %d, but %s is %s (install Node.js %d, or pass -node <path>)", NodeMajor, path, version, NodeMajor)
	}
	return version, nil
}
