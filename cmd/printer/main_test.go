//go:build !windows

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Exercise the actual CLI in an isolated directory, including shutdown as soon
// as startup becomes visible. No project .env, network service or printer is used.
func TestCLIIdentityAndGracefulShutdown(t *testing.T) {
	root := t.TempDir()
	binary := filepath.Join(root, "printer")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "build", "-mod=vendor", "-o", binary, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	var env []string
	for _, v := range os.Environ() {
		key, _, _ := strings.Cut(v, "=")
		if strings.HasPrefix(key, "MQTT_") || strings.HasPrefix(key, "AGENT_") || key == "WEB_URL" || key == "PRINTER_AGENT_API_KEY" || key == "HEARTBEAT_INTERVAL" || key == "DRY_RUN" || key == "ALLOW_LEGACY_PAYLOAD" || key == "APPDATA" || key == "ProgramData" {
			continue
		}
		env = append(env, v)
	}
	identity := func(name string) string {
		cmd := exec.CommandContext(ctx, binary, "-show-device-id", "-data-dir", filepath.Join(root, name))
		cmd.Dir = root
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("show identity: %v", err)
		}
		id := strings.TrimSpace(string(out))
		if len(id) != 36 {
			t.Fatal("invalid UUID")
		}
		return id
	}
	first := identity("a")
	if identity("a") != first || identity("b") == first {
		t.Fatal("installation identity was not persistent and distinct")
	}
	pairingAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/printer/agents/"+first+"/browser-pairings" || r.Header.Get("Authorization") != "Bearer cli-private-api-key" {
			t.Error("CLI sent incorrect pairing identity or authorization")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"device_id":%q,"browser_count":3,"checked_at":"2026-12-08T14:00:00+00:00"}`, first)
	}))
	defer pairingAPI.Close()
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("MQTT_BROKER_URL=wss://127.0.0.1:1/mqtt\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, explicit := range []bool{false, true} {
		args := []string{"-dry-run", "-data-dir", filepath.Join(root, "a")}
		if explicit {
			args = append(args, "-headless")
		}
		cmd := exec.CommandContext(ctx, binary, args...)
		cmd.Dir = root
		cmd.Env = env
		if explicit {
			cmd.Env = append(append([]string(nil), env...), "WEB_URL="+pairingAPI.URL, "PRINTER_AGENT_API_KEY=cli-private-api-key")
		}
		stderr, err := cmd.StderrPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		defer cmd.Process.Kill()
		scanner := bufio.NewScanner(stderr)
		if !scanner.Scan() || !strings.Contains(scanner.Text(), "Print Agent started") {
			t.Fatal("CLI did not start")
		}
		if !json.Valid([]byte(scanner.Text())) {
			t.Fatal("non-TTY startup did not use structured JSON")
		}
		if explicit {
			found := false
			for scanner.Scan() {
				if !json.Valid(scanner.Bytes()) || strings.Contains(scanner.Text(), "cli-private-api-key") {
					t.Fatal("unsafe CLI log output")
				}
				if strings.Contains(scanner.Text(), "Browser pairing checked") && strings.Contains(scanner.Text(), "browser_count=3") {
					found = true
					break
				}
			}
			if !found {
				t.Fatal("CLI never reported pairing API count")
			}
		}
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		for scanner.Scan() {
			if !json.Valid(scanner.Bytes()) {
				t.Fatal("headless logging contains terminal rendering")
			}
		}
		if err := cmd.Wait(); err != nil {
			t.Fatalf("graceful shutdown failed: %v", err)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "a", "logs", "agent.log"))
	if err != nil || len(data) == 0 {
		t.Fatal("detailed log file was not written")
	}
}
