// Command versus plays an agent of the current code (the working tree) against
// the same agent of another version of the repository.
//
// The other version is extracted to a temporary directory and built into one
// program with the current code by means of an overlay of go build, so nothing
// is written to the working tree.
package main

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"shogello/strength"
)

const (
	module = "shogello"
	// Directories that exist only in the overlay: the old version and the copy
	// of the side package that uses it.
	oldDir     = "versusold"
	oldSideDir = "versusoldside"

	driverFile = "tools/versus/driver/main.go"
	sideFile   = "tools/versus/side/side.go"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	code := run(ctx, ".", os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

var errNoStrength = errors.New("has no strength package (it is too old to be compared)")

// run is the command on the repository that dir is in; it returns the exit code.
func run(ctx context.Context, dir string, args []string, stdout, stderr io.Writer) int {
	printf := func(w io.Writer, format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }
	fs := flag.NewFlagSet("versus", flag.ContinueOnError)
	fs.SetOutput(stderr)
	games := fs.Int("games", 200, "games to play: two from each opening, swapping who moves first")
	seed := fs.Int64("seed", 1, "random seed of the openings and the agents")
	fs.Usage = func() {
		printf(stderr, "usage: versus [flags] <version> <agent>\n")
		fs.PrintDefaults()
	}
	// Flags may also follow the arguments.
	var rest []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if fs.NArg() == 0 {
			break
		}
		rest = append(rest, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(rest) != 2 {
		fs.Usage()
		return 2
	}
	version, agent := rest[0], rest[1]
	if *games < 2 || *games%2 != 0 {
		printf(stderr, "error: --games must be a positive even number\n")
		return 2
	}
	if _, err := strength.ParseAgent(agent); err != nil {
		printf(stderr, "error: %v\n", err)
		return 2
	}

	root, err := output(ctx, dir, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		printf(stderr, "error: %v\n", err)
		return 1
	}
	root = strings.TrimSuffix(root, "\n")
	commit, err := output(ctx, root, "git", "rev-parse", "--verify", "--quiet", "--end-of-options", version+"^{commit}")
	if err != nil {
		printf(stderr, "error: unknown version %q\n", version)
		return 1
	}
	commit = strings.TrimSpace(commit)

	tmp, err := os.MkdirTemp("", "shogello-versus-")
	if err != nil {
		printf(stderr, "error: %v\n", err)
		return 1
	}
	defer func() {
		if err := os.RemoveAll(tmp); err != nil {
			printf(stderr, "warning: %v\n", err)
		}
	}()

	program, err := build(ctx, root, tmp, commit)
	if err != nil {
		switch currentErr := goBuild(ctx, root, tmp, "", filepath.Join(tmp, "current")); {
		case ctx.Err() != nil:
			printf(stderr, "error: interrupted\n")
		case currentErr != nil:
			printf(stderr, "error: the current code cannot be built: %v\n", currentErr)
		case errors.Is(err, errNoStrength):
			printf(stderr, "error: version %s %v\n", version, err)
		default:
			printf(stderr, "error: version %s cannot be built into the program with the current code: %v\n", version, err)
		}
		return 1
	}
	printf(stdout, "current: the working tree, old: %s (%.12s), agent: %s, seed: %d\n", version, commit, agent, *seed)
	cmd := exec.CommandContext(ctx, program, "-agent", agent, "-old", version,
		"-games", strconv.Itoa(*games), "-seed", strconv.FormatInt(*seed, 10))
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			printf(stderr, "error: interrupted\n")
			return 1
		}
		if _, exited := errors.AsType[*exec.ExitError](err); !exited {
			printf(stderr, "error: %v\n", err)
		}
		return 1
	}
	return 0
}

// output runs a command in dir and returns what it prints.
func output(ctx context.Context, dir, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", name, args[0], err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

// build makes the driver with the version of commit as its old side, using tmp
// for every file it writes, and returns the path of the program.
func build(ctx context.Context, root, tmp, commit string) (string, error) {
	// overlay maps paths in the repository to the files that the build reads.
	overlay := map[string]string{}
	add := func(name string, data []byte) error {
		file := filepath.Join(tmp, "src", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		overlay[filepath.Join(root, filepath.FromSlash(name))] = file
		return os.WriteFile(file, data, 0o644)
	}
	// rewritten adds the file of the working tree from as name, with its imports
	// changed by rename.
	rewritten := func(from, name string, rename func(alias, path string) string) error {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(from)))
		if err != nil {
			return err
		}
		if data, err = rewriteImports(data, rename); err != nil {
			return fmt.Errorf("%s: %w", from, err)
		}
		return add(name, data)
	}

	if err := extract(ctx, root, commit, add); err != nil {
		return "", err
	}
	strengthDir := filepath.Join(root, oldDir, "strength") + string(filepath.Separator)
	hasStrength := false
	for name := range overlay {
		hasStrength = hasStrength || strings.HasPrefix(name, strengthDir)
	}
	if !hasStrength {
		return "", errNoStrength
	}
	// The side package uses the old version, but the same match package.
	err := rewritten(sideFile, oldSideDir+"/side.go", func(_, p string) string {
		if strings.HasPrefix(p, module+"/tools/") {
			return p
		}
		return oldImport(p)
	})
	if err != nil {
		return "", err
	}
	err = rewritten(driverFile, driverFile, func(alias, p string) string {
		if alias == "oldside" {
			return module + "/" + oldSideDir
		}
		return p
	})
	if err != nil {
		return "", err
	}

	data, err := json.Marshal(map[string]any{"Replace": overlay})
	if err != nil {
		return "", err
	}
	overlayFile := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(overlayFile, data, 0o644); err != nil {
		return "", err
	}
	program := filepath.Join(tmp, "driver")
	if err := goBuild(ctx, root, tmp, overlayFile, program); err != nil {
		return "", err
	}
	return program, nil
}

// goBuild builds the driver as program, with the overlay file if one is given.
// The work directory of go build is under tmp too, so that it is removed even
// when the build is killed.
func goBuild(ctx context.Context, root, tmp, overlayFile, program string) error {
	work := filepath.Join(tmp, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false",
		"-overlay", overlayFile, "-o", program, "./"+path.Dir(driverFile))
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOTMPDIR="+work)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go build: %w\n%s", err, out.String())
	}
	return nil
}

// extract adds the Go files of commit, apart from tests, under oldDir.
func extract(ctx context.Context, root, commit string, add func(name string, data []byte) error) error {
	archive, err := output(ctx, root, "git", "archive", "--format=tar", commit)
	if err != nil {
		return err
	}
	r := tar.NewReader(strings.NewReader(archive))
	for {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg || !strings.HasSuffix(h.Name, ".go") || strings.HasSuffix(h.Name, "_test.go") ||
			!filepath.IsLocal(h.Name) {
			continue
		}
		data, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		data, err = rewriteImports(data, func(_, p string) string { return oldImport(p) })
		if err != nil {
			return fmt.Errorf("%s: %w", h.Name, err)
		}
		if err := add(oldDir+"/"+h.Name, data); err != nil {
			return err
		}
	}
}

// oldImport is the path under which the old version has the package of p.
func oldImport(p string) string {
	if rest, ok := strings.CutPrefix(p, module+"/"); ok {
		return module + "/" + oldDir + "/" + rest
	}
	return p
}

// rewriteImports changes the path of each import of a Go file to what rename
// returns for its name (empty if it has none) and path.
func rewriteImports(src []byte, rename func(alias, path string) string) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(src)
	// From the last import on, so that the offsets of the others stay.
	for _, spec := range slices.Backward(f.Imports) {
		p, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, err
		}
		alias := ""
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		start := fset.Position(spec.Path.Pos()).Offset
		end := start + len(spec.Path.Value)
		out = slices.Concat(out[:start], []byte(strconv.Quote(rename(alias, p))), out[end:])
	}
	return out, nil
}
