package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSeesAProgramRunningInAFolder(t *testing.T) {
	if len(os.Args) > 0 && os.Getenv("WAIT") != "" {
		io.ReadAll(os.Stdin)
		os.Exit(0)
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip()
	}
	dir := t.TempDir()
	me, _ := os.Executable()
	exe := filepath.Join(dir, "Game.exe")
	os.WriteFile(exe, readFile(t, me), 0o755)
	if open, err := runningIn(dir); err != nil || len(open) != 0 {
		t.Fatalf("before: %v %v", open, err)
	}
	cmd := exec.Command(exe, "-test.run", "TestSeesAProgramRunningInAFolder")
	cmd.Env = append(os.Environ(), "WAIT=1")
	in, _ := cmd.StdinPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	open, err := runningIn(dir)
	in.Close()
	cmd.Wait()
	if err != nil || len(open) != 1 || open[0] != "Game.exe" {
		t.Errorf("while open: %v %v", open, err)
	}
}
