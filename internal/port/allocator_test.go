package port

import (
	"testing"

	"activator/internal/config"
)

func TestFindNextPortsSingle(t *testing.T) {
	opts := DefaultAllocatorOptions()
	opts.MinPort = 20000
	opts.MaxPort = 20010
	opts.Prober = func(p int) bool {
		return false // All ports free
	}

	ports, err := FindNextPorts(opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ports) != 1 {
		t.Fatalf("expected 1 port, got %d", len(ports))
	}
	if ports[0] != 20000 {
		t.Errorf("expected 20000, got %d", ports[0])
	}
}

func TestFindNextPortsSkipsOccupiedAndBlacklist(t *testing.T) {
	ws := &config.Workspace{
		Name: "Test Workspace",
		Services: []config.Service{
			{Name: "S1", Port: 20000},
			{Name: "S2", Port: 20001},
		},
	}

	opts := DefaultAllocatorOptions()
	opts.MinPort = 20000
	opts.MaxPort = 20010
	opts.Workspaces = []*config.Workspace{ws}
	opts.Blacklist = []int{20002}
	opts.Prober = func(p int) bool {
		// Mock port 20003 as actively listening
		return p == 20003
	}

	ports, err := FindNextPorts(opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ports) != 1 {
		t.Fatalf("expected 1 port, got %d", len(ports))
	}
	// 20000, 20001 in config, 20002 in blacklist, 20003 listening -> 20004
	if ports[0] != 20004 {
		t.Errorf("expected port 20004, got %d", ports[0])
	}
}

func TestFindNextPortsConsecutive(t *testing.T) {
	opts := DefaultAllocatorOptions()
	opts.MinPort = 20000
	opts.MaxPort = 20010
	opts.Count = 3
	opts.Consecutive = true
	opts.Prober = func(p int) bool {
		// 20001 is listening, so block [20000, 20001, 20002] fails
		// Next candidate 20002 -> [20002, 20003, 20004] succeeds
		return p == 20001
	}

	ports, err := FindNextPorts(opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ports) != 3 {
		t.Fatalf("expected 3 ports, got %d", len(ports))
	}
	if ports[0] != 20002 || ports[1] != 20003 || ports[2] != 20004 {
		t.Errorf("expected [20002, 20003, 20004], got %v", ports)
	}
}

func TestFindNextPortsWrapAround(t *testing.T) {
	opts := DefaultAllocatorOptions()
	opts.MinPort = 20000
	opts.MaxPort = 20005
	opts.StartPort = 20004
	opts.Count = 2
	opts.Consecutive = false
	opts.Prober = func(p int) bool {
		// 20005 is in use
		return p == 20005
	}

	// Range 20000..20005. Start 20004.
	// 20004 is free -> [20004]
	// 20005 is busy
	// Wraps around to 20000: free -> [20004, 20000]
	ports, err := FindNextPorts(opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ports) != 2 {
		t.Fatalf("expected 2 ports, got %d", len(ports))
	}
	if ports[0] != 20004 || ports[1] != 20000 {
		t.Errorf("expected [20004, 20000], got %v", ports)
	}
}

func TestFindNextPortsExhausted(t *testing.T) {
	opts := DefaultAllocatorOptions()
	opts.MinPort = 20000
	opts.MaxPort = 20002
	opts.Count = 2
	opts.Prober = func(p int) bool {
		return true // All ports in use
	}

	_, err := FindNextPorts(opts)
	if err == nil {
		t.Errorf("expected error when range exhausted, got nil")
	}
}
