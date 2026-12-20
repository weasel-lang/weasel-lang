package emit

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
)

// Build runs go build on the generated module in genDir and writes the
// executable to exe.
//
// The go command is the one on PATH. The build is static and offline: the
// environment sets CGO_ENABLED=0, GOPROXY=off (the module has no
// dependencies, so it never needs the network), GOWORK=off (an enclosing
// go.work must not pull the module in), GOTOOLCHAIN=local (no toolchain
// download) and an empty GOFLAGS (the user's flags must not change the
// build). VCS stamping is off, since the generation directory usually sits
// inside the user's repository.
//
// A failed build of a module that passed the self-check is a compiler bug,
// reported as WSL9003 with the go command's output.
func Build(ctx context.Context, genDir, exe string) []diag.Diagnostic {
	absGenDir, err := filepath.Abs(genDir)
	if err != nil {
		return []diag.Diagnostic{diag.OutputUnusable.Global("Cannot resolve the generation directory '%s': %v", genDir, err)}
	}
	absExe, err := filepath.Abs(exe)
	if err != nil {
		return []diag.Diagnostic{diag.OutputUnusable.Global("Cannot resolve the output path '%s': %v", exe, err)}
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		return []diag.Diagnostic{diag.OutputUnusable.Global("Cannot find the go command, which weasel needs to build executables (Go %s or later): %v", GoVersion, err)}
	}
	cmd := exec.CommandContext(ctx, goTool, "build", "-buildvcs=false", "-o", absExe, ".")
	cmd.Dir = absGenDir
	cmd.Env = BuildEnv(os.Environ())
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		msg := strings.TrimRight(out.String(), "\n")
		if msg == "" {
			msg = err.Error()
		}
		return []diag.Diagnostic{diag.GoBuild.Global("go build failed on the generated module in '%s':\n%s",
			absGenDir, indent(msg))}
	}
	return nil
}

// BuildEnv returns environ with the settings that Build runs go build
// under, replacing any the environment already has.
func BuildEnv(environ []string) []string {
	set := []string{"CGO_ENABLED=0", "GOPROXY=off", "GOWORK=off", "GOTOOLCHAIN=local", "GOFLAGS="}
	env := make([]string, 0, len(environ)+len(set))
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		overridden := false
		for _, s := range set {
			if strings.HasPrefix(s, name+"=") {
				overridden = true
				break
			}
		}
		if !overridden {
			env = append(env, kv)
		}
	}
	return append(env, set...)
}

// indent prefixes each line of s with two spaces, the indentation of a
// continuation line in a diagnostic message.
func indent(s string) string {
	return "  " + strings.ReplaceAll(s, "\n", "\n  ")
}
