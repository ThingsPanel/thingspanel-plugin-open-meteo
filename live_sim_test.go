//go:build tpsim

package main

import (
	"context"
	"net"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestLivePythonSimulatorDiscoverCollect(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is unavailable")
	}
	cmd := exec.Command("python3", filepath.Join("live", "sim.py"))
	// The simulator uses the documented port. Skip if another process already owns it.
	probe, err := net.Listen("tcp", "127.0.0.1:8080")
	if err != nil {
		t.Skip("simulator port 8080 is already in use")
	}
	_ = probe.Close()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	endpoint := "http://127.0.0.1:8080/v1/forecast"
	deadline := time.Now().Add(3 * time.Second)
	var devices []Device
	for time.Now().Before(deadline) {
		devices, err = Discover(context.Background(), testConfig(endpoint))
		if err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("simulator did not become ready: %v", err)
	}
	readings, err := Collect(context.Background(), testConfig(endpoint))
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || readings[devices[0].ID]["temperature_2m"] != 23.4 || readings[devices[0].ID]["relative_humidity_2m"] != float64(56) {
		t.Fatalf("unexpected simulated result devices=%#v readings=%#v", devices, readings)
	}
}
