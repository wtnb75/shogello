package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// clearGitEnv removes the variables that tell git which repository to use.
func clearGitEnv() {
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "GIT_") {
			_ = os.Unsetenv(name)
		}
	}
}

// A git hook sets GIT_DIR and others, with which the git commands of the tests
// would work on the real repository instead of the temporary one.
func TestMain(m *testing.M) {
	clearGitEnv()
	os.Exit(m.Run())
}

func TestGitEnvIsIgnored(t *testing.T) {
	decoy := filepath.Join(t.TempDir(), "decoy")
	t.Setenv("GIT_DIR", decoy)
	clearGitEnv()
	fixture(t)
	if _, err := os.Stat(decoy); err == nil {
		t.Errorf("the fixture used GIT_DIR")
	}
}

// git runs git in dir and returns its output.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// fixture makes a git repository with a copy of the code of this one and one commit.
func fixture(t *testing.T) string {
	t.Helper()
	src, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	files := git(t, src, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", "*.go", "go.mod", "go.sum")
	for _, name := range strings.Split(strings.TrimSuffix(files, "\x00"), "\x00") {
		data, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "init", "-q")
	commit(t, dir, "base")
	return dir
}

func commit(t *testing.T, dir, message string) {
	t.Helper()
	git(t, dir, "add", "-A", "-f")
	git(t, dir, "commit", "-q", "-m", message)
}

// patch replaces old, which must be in the file, with new, and returns a
// function that restores the file.
func patch(t *testing.T, dir, name, old, new string) (restore func()) {
	t.Helper()
	path := filepath.Join(dir, name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("%s has no %q", name, old)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// versus runs the command on dir and checks that it leaves neither temporary
// files nor a change in the working tree behind.
func versus(t *testing.T, dir string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	before := git(t, dir, "status", "--porcelain", "--ignored")
	var out, errOut strings.Builder
	code = run(context.Background(), dir, args, &out, &errOut)
	if after := git(t, dir, "status", "--porcelain", "--ignored"); after != before {
		t.Errorf("the working tree changed:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	left, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range left {
		t.Errorf("left in the temporary directory: %s", e.Name())
	}
	return code, out.String(), errOut.String()
}

var scoreRE = regexp.MustCompile(`current score ([0-9.]+)% \(95% CI [0-9.]+% - [0-9.]+%\)`)

func score(t *testing.T, stdout string) float64 {
	t.Helper()
	m := scoreRE.FindStringSubmatch(stdout)
	if m == nil {
		t.Fatalf("no score in:\n%s", stdout)
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestHeadCompletesAndRepeats(t *testing.T) {
	dir := fixture(t)
	code, first, stderr := versus(t, dir, "HEAD", "greedy", "--games", "4", "--seed", "7")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"games 4", "wins-losses-draws"} {
		if !strings.Contains(first, want) {
			t.Errorf("no %q in:\n%s", want, first)
		}
	}
	score(t, first)
	_, second, _ := versus(t, dir, "--games", "4", "--seed", "7", "HEAD", "greedy")
	if first != second {
		t.Errorf("the same seed gave different results:\n%s\n%s", first, second)
	}
}

// The greedy agent of one side is patched to play the first legal move, so the
// score shows which code each side runs and that it is the current one's.
func TestEachSideRunsItsOwnCode(t *testing.T) {
	const signature = "func (a *GreedyAgent) Choose(ctx context.Context, state *engine.State, legal []engine.Move) (engine.Move, error) {\n"
	const weak = signature + "\tif len(legal) > 0 {\n\t\treturn legal[0], nil\n\t}\n"

	dir := fixture(t)
	restore := patch(t, dir, "client/greedy.go", signature, weak)
	commit(t, dir, "weak greedy")
	restore() // only the old version is weak
	code, out, stderr := versus(t, dir, "HEAD", "greedy", "--games", "20")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if got := score(t, out); got < 75 {
		t.Errorf("against a weak old version the score is %.1f%%", got)
	}

	commit(t, dir, "good greedy")
	patch(t, dir, "client/greedy.go", signature, weak) // only the current one is weak
	code, out, stderr = versus(t, dir, "HEAD", "greedy", "--games", "20")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if got := score(t, out); got > 25 {
		t.Errorf("as the weak current version the score is %.1f%%", got)
	}
}

func TestBrokenCurrentCodeIsNotBlamedOnTheVersion(t *testing.T) {
	dir := fixture(t)
	patch(t, dir, "client/greedy.go", "func (a *GreedyAgent) Choose(", "func (a *GreedyAgent) Choose(broken ")
	code, _, stderr := versus(t, dir, "HEAD", "greedy")
	if code == 0 || !strings.Contains(stderr, "the current code cannot be built") || strings.Contains(stderr, "version HEAD") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

func TestVersionWithoutStrength(t *testing.T) {
	dir := fixture(t)
	away := filepath.Join(t.TempDir(), "strength")
	if err := os.Rename(filepath.Join(dir, "strength"), away); err != nil {
		t.Fatal(err)
	}
	commit(t, dir, "no strength")
	git(t, dir, "tag", "old")
	if err := os.Rename(away, filepath.Join(dir, "strength")); err != nil {
		t.Fatal(err)
	}
	commit(t, dir, "with strength")
	code, _, stderr := versus(t, dir, "old", "greedy")
	if code == 0 || !strings.Contains(stderr, "version old has no strength package") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

func TestInterruptedBuildLeavesNothing(t *testing.T) {
	dir := fixture(t)
	// An empty cache makes the build long enough to be interrupted.
	t.Setenv("GOCACHE", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	go func() {
		for ctx.Err() == nil {
			if m, _ := filepath.Glob(filepath.Join(tmp, "shogello-versus-*", "overlay.json")); len(m) > 0 {
				time.Sleep(time.Second)
				cancel()
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	var out, errOut strings.Builder
	code := run(ctx, dir, []string{"HEAD", "greedy"}, &out, &errOut)
	if code == 0 || !strings.Contains(errOut.String(), "interrupted") {
		t.Errorf("exit %d: %s", code, errOut.String())
	}
	left, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range left {
		t.Errorf("left in the temporary directory: %s", e.Name())
	}
}

func TestErrors(t *testing.T) {
	dir := fixture(t)
	// Each of these commits one change to the old version only.
	old := func(name, file, from, to string) {
		restore := patch(t, dir, file, from, to)
		commit(t, dir, name)
		git(t, dir, "tag", name)
		restore()
		commit(t, dir, "restore "+name)
	}
	old("no-build", "strength/spec.go", "func ParseAgent(spec string)", "func ParseAgent(spec string, _ int)")
	old("no-greedy", "strength/spec.go", `"greedy":`, `"grabby":`)
	old("other-rules", "engine/movegen.go", "func (s *State) Legal() []Move {\n",
		"func (s *State) Legal() []Move {\n\treturn s.allLegal()[1:]\n}\n\nfunc (s *State) allLegal() []Move {\n")

	for _, c := range []struct {
		name string
		args []string
		want []string
	}{
		{"unknown version", []string{"nothing", "greedy"}, []string{`unknown version "nothing"`}},
		{"version that cannot be built", []string{"no-build", "greedy"}, []string{"no-build", "cannot be built", "ParseAgent"}},
		{"unknown agent", []string{"HEAD", "nobody"}, []string{`unknown agent "nobody"`}},
		{"agent unknown to the version", []string{"no-greedy", "greedy"}, []string{"no-greedy", `unknown agent "greedy"`}},
		{"version with other moves", []string{"other-rules", "greedy"}, []string{"other-rules", "legal moves differ"}},
		{"no arguments", nil, []string{"usage:"}},
		{"odd games", []string{"--games", "3", "HEAD", "greedy"}, []string{"--games"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, stdout, stderr := versus(t, dir, c.args...)
			if code == 0 {
				t.Fatalf("exit 0:\n%s", stdout)
			}
			if scoreRE.MatchString(stdout) {
				t.Errorf("a score was printed:\n%s", stdout)
			}
			for _, want := range c.want {
				if !strings.Contains(stderr, want) {
					t.Errorf("no %q in:\n%s", want, stderr)
				}
			}
		})
	}
}
