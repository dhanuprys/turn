package port

import (
	"fmt"
	"net"
	"time"

	"activator/internal/config"
)

// PortProberFunc determines if a port is currently listening on the host.
type PortProberFunc func(port int) bool

// AllocatorOptions contains parameters for finding and allocating free ports.
type AllocatorOptions struct {
	Count        int                 // Number of ports to find (default: 1)
	Consecutive  bool                // Require consecutive ports
	StartPort    int                 // Starting port (0 means use MinPort)
	MinPort      int                 // Lower bound (e.g. 20000)
	MaxPort      int                 // Upper bound (e.g. 29999)
	Blacklist    []int               // Reserved ports to skip
	Workspaces   []*config.Workspace // Workspaces whose configured ports should be skipped
	ProbeTimeout time.Duration       // Timeout for probing live socket (default: 30ms)
	Prober       PortProberFunc      // Optional custom prober for tests
}

// DefaultAllocatorOptions returns standard options with safe bounds.
func DefaultAllocatorOptions() AllocatorOptions {
	return AllocatorOptions{
		Count:        1,
		Consecutive:  false,
		MinPort:      config.DefaultPortMin,
		MaxPort:      config.DefaultPortMax,
		Blacklist:    config.DefaultReservedPorts,
		ProbeTimeout: 30 * time.Millisecond,
	}
}

// IsPortInUse probes whether a TCP port is currently active on loopback (IPv4/IPv6).
func IsPortInUse(port int, timeout time.Duration) bool {
	if port <= 0 || port > 65535 {
		return true
	}
	if timeout <= 0 {
		timeout = 30 * time.Millisecond
	}

	target4 := fmt.Sprintf("127.0.0.1:%d", port)
	conn, err := net.DialTimeout("tcp", target4, timeout)
	if err == nil {
		_ = conn.Close()
		return true
	}

	target6 := fmt.Sprintf("[::1]:%d", port)
	conn6, err6 := net.DialTimeout("tcp", target6, timeout)
	if err6 == nil {
		_ = conn6.Close()
		return true
	}

	return false
}

// FindNextPorts searches for available, conflict-free ports according to AllocatorOptions.
func FindNextPorts(opts AllocatorOptions) ([]int, error) {
	if opts.Count <= 0 {
		opts.Count = 1
	}
	if opts.MinPort <= 0 {
		opts.MinPort = config.DefaultPortMin
	}
	if opts.MaxPort <= 0 {
		opts.MaxPort = config.DefaultPortMax
	}
	if opts.MinPort > opts.MaxPort {
		return nil, fmt.Errorf("min port %d cannot be greater than max port %d", opts.MinPort, opts.MaxPort)
	}

	probe := opts.Prober
	if probe == nil {
		timeout := opts.ProbeTimeout
		if timeout <= 0 {
			timeout = 30 * time.Millisecond
		}
		probe = func(p int) bool {
			return IsPortInUse(p, timeout)
		}
	}

	// 1. Build static occupied set (configs + blacklist)
	occupied := make(map[int]bool)
	for _, p := range opts.Blacklist {
		if p > 0 {
			occupied[p] = true
		}
	}
	for _, ws := range opts.Workspaces {
		for _, svc := range ws.Services {
			p := svc.Port
			if p <= 0 {
				p = config.ExtractPort(svc.Command)
			}
			if p > 0 {
				occupied[p] = true
			}
		}
	}

	start := opts.StartPort
	if start < opts.MinPort {
		start = opts.MinPort
	}
	if start > opts.MaxPort {
		return nil, fmt.Errorf("start port %d is greater than max port %d", start, opts.MaxPort)
	}

	isFree := func(p int) bool {
		if p < opts.MinPort || p > opts.MaxPort {
			return false
		}
		if occupied[p] {
			return false
		}
		return !probe(p)
	}

	// 2. Search candidate range
	if opts.Consecutive {
		// Consecutive block search
		for p := start; p <= opts.MaxPort-opts.Count+1; p++ {
			allFree := true
			for offset := 0; offset < opts.Count; offset++ {
				target := p + offset
				if !isFree(target) {
					allFree = false
					p = target // Advance loop past the blocked port
					break
				}
			}
			if allFree {
				result := make([]int, opts.Count)
				for i := 0; i < opts.Count; i++ {
					result[i] = p + i
				}
				return result, nil
			}
		}

		// Optional wrap-around if start was set higher than MinPort
		if start > opts.MinPort {
			for p := opts.MinPort; p < start && p <= opts.MaxPort-opts.Count+1; p++ {
				allFree := true
				for offset := 0; offset < opts.Count; offset++ {
					target := p + offset
					if !isFree(target) {
						allFree = false
						p = target
						break
					}
				}
				if allFree {
					result := make([]int, opts.Count)
					for i := 0; i < opts.Count; i++ {
						result[i] = p + i
					}
					return result, nil
				}
			}
		}

		return nil, fmt.Errorf("could not find a consecutive block of %d free ports in range %d-%d", opts.Count, opts.MinPort, opts.MaxPort)
	}

	// Non-consecutive search
	var result []int
	for p := start; p <= opts.MaxPort; p++ {
		if isFree(p) {
			result = append(result, p)
			if len(result) == opts.Count {
				return result, nil
			}
		}
	}

	// Wrap around if start was set
	if start > opts.MinPort && len(result) < opts.Count {
		for p := opts.MinPort; p < start; p++ {
			if isFree(p) {
				result = append(result, p)
				if len(result) == opts.Count {
					return result, nil
				}
			}
		}
	}

	if len(result) < opts.Count {
		return nil, fmt.Errorf("only found %d free ports (needed %d) in range %d-%d", len(result), opts.Count, opts.MinPort, opts.MaxPort)
	}

	return result, nil
}
