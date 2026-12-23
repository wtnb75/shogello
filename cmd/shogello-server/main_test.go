package main

import (
	"bufio"
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"shogello/proto"
)

// runMain makes the test binary run main instead of the tests.
const runMain = "SHOGELLO_SERVER_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMain) != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().String()
}

// queue connects to the server, greets it and queues.
func queue(ctx context.Context, t *testing.T, url, name string) *websocket.Conn {
	t.Helper()
	var ws *websocket.Conn
	for {
		var err error
		if ws, _, err = websocket.Dial(ctx, url, nil); err == nil {
			break
		}
		if ctx.Err() != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Cleanup(func() { _ = ws.CloseNow() })
	for _, msg := range []any{proto.Hello{Name: name, Protocol: proto.Version}, proto.Queue{}} {
		data, err := proto.Encode(msg)
		if err != nil {
			t.Fatal(err)
		}
		if err := ws.Write(ctx, websocket.MessageText, data); err != nil {
			t.Fatal(err)
		}
	}
	return ws
}

func TestSecondSignalExitsAtOnce(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	addr := freeAddr(t)
	cmd := exec.CommandContext(ctx, os.Args[0],
		"--addr", addr, "--data-dir", t.TempDir(), "--move-timeout", "1h")
	cmd.Env = append(os.Environ(), runMain+"=1")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waiting, eof := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(eof)
		for sc := bufio.NewScanner(stderr); sc.Scan(); {
			t.Log(sc.Text())
			if strings.Contains(sc.Text(), "INFO waiting for running games") {
				close(waiting)
			}
		}
	}()

	// The reader logs through t, so it must end before the test does.
	defer func() {
		_ = cmd.Process.Kill()
		<-eof
	}()

	// A game that would last for hours: nobody moves.
	url := "ws://" + addr + "/ws"
	for _, ws := range []*websocket.Conn{queue(ctx, t, url, "alpha"), queue(ctx, t, url, "beta")} {
		for range 2 { // welcome, matched
			if _, _, err := ws.Read(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}

	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	select {
	case <-waiting:
	case <-eof:
		t.Fatal("exited on the first signal with a game running")
	case <-ctx.Done():
		t.Fatal("the first signal did not stop the server")
	}
	select {
	case <-eof:
		t.Fatal("exited on the first signal with a game running")
	case <-time.After(200 * time.Millisecond):
	}

	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	select {
	case <-eof:
	case <-time.After(5 * time.Second):
		t.Fatal("still running after the second signal")
	}
	var exit *exec.ExitError
	if err := cmd.Wait(); !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Errorf("Wait = %v, want exit status 1", err)
	}
	if ctx.Err() != nil {
		t.Fatal("killed by the test timeout")
	}
}

func TestRejectsUnusableFlags(t *testing.T) {
	for _, args := range [][]string{
		{"--stones", "-1"},
		{"--move-limit", "0"},
		{"--move-limit", "-1"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0],
				append([]string{"--addr", freeAddr(t), "--data-dir", t.TempDir()}, args...)...)
			cmd.Env = append(os.Environ(), runMain+"=1")
			out, err := cmd.CombinedOutput()
			if ctx.Err() != nil {
				t.Fatalf("the server started; output: %s", out)
			}
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("err = %v, want a non-zero exit; output: %s", err, out)
			}
			if want := args[0] + " must be"; !strings.Contains(string(out), want) {
				t.Errorf("output = %s, want it to contain %q", out, want)
			}
		})
	}
}

func TestZeroStonesStarts(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	addr := freeAddr(t)
	cmd := exec.CommandContext(ctx, os.Args[0],
		"--addr", addr, "--data-dir", t.TempDir(), "--stones", "0")
	cmd.Env = append(os.Environ(), runMain+"=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	url := "ws://" + addr + "/ws"
	ws := queue(ctx, t, url, "alpha")
	queue(ctx, t, url, "beta")
	var msg any
	for range 2 { // welcome, matched
		_, data, err := ws.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if msg, err = proto.Decode(data); err != nil {
			t.Fatal(err)
		}
	}
	if m, ok := msg.(proto.Matched); !ok || m.Stones != 0 {
		t.Errorf("got %#v, want matched with 0 stones", msg)
	}
}
