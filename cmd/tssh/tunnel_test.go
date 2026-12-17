package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMultipleForwards(t *testing.T) {
	target, specs, _, _ := parseSSHArgs([]string{"-N", "-L", "15432:5432", "-L", "16379:localhost:6379", "demo"})
	ports, host, err := parseForwards(specs, true)
	if err != nil || target != "demo" || host != "" || !slices.Equal(ports, []mapping{{Local: 15432, Remote: 5432}, {Local: 16379, Remote: 6379}}) {
		t.Fatal(target, ports, host, err)
	}
	for _, specs := range [][]string{{"1", "1:2"}, {"0"}, {"1:65536"}, {"1:db:2"}, {"1:"}} {
		if _, _, err := parseForwards(specs, false); err == nil {
			t.Fatal(specs)
		}
	}
}

func TestPresetEditAndStorage(t *testing.T) {
	p := preset{Name: "demo", InstanceID: "i-test", Ports: []mapping{{Local: 1, Remote: 2}}}
	q, err := parsePreset(p, []string{"--rename", "new", "-L", "3:4"}, true)
	if err != nil || q.Name != "new" || q.InstanceID != p.InstanceID || len(q.Ports) != 1 || q.Ports[0].Remote != 4 || p.Ports[0].Remote != 2 {
		t.Fatal(q, err)
	}
	dir := t.TempDir()
	if err := writeJSON(filepath.Join(dir, "presets.json"), []preset{q}); err != nil {
		t.Fatal(err)
	}
	ps, err := presetsAt(dir)
	if err != nil || findPreset(ps, "new") != 0 || findPreset(ps, "demo") != -1 {
		t.Fatal(ps, err)
	}
}

func TestIgnoreStaleTunnelEvenIfPIDExists(t *testing.T) {
	dir := t.TempDir()
	e := tunnelEntry{ID: "t-stale", PID: os.Getpid()}
	base := filepath.Join(dir, e.ID)
	if err := writeJSON(base+".json", e); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(base+".lock", nil, 0600); err != nil {
		t.Fatal(err)
	}
	if runs, err := activeTunnels(dir); err != nil || len(runs) != 0 {
		t.Fatal(runs, err)
	}
}
