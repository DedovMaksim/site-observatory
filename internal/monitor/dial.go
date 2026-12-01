package monitor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"
)

type resolvedDial func(context.Context, string, string) (net.Conn, error)

// Interleave address families while preserving the resolver's first preference
// and order within each family. Every address has already passed resolve's
// private-address checks; never resolve the hostname a second time.
func interleaveIPs(ips []net.IP) []net.IP {
	var v4, v6 []net.IP
	for _, ip := range ips {
		if ip.To4() != nil { v4 = append(v4, ip) } else { v6 = append(v6, ip) }
	}
	first, second := v4, v6
	if len(ips) > 0 && ips[0].To4() == nil { first, second = v6, v4 }
	out := make([]net.IP, 0, len(ips))
	for len(first) > 0 || len(second) > 0 {
		if len(first) > 0 { out = append(out, first[0]); first = first[1:] }
		if len(second) > 0 { out = append(out, second[0]); second = second[1:] }
	}
	return out
}

// Sequential fallback with bounded per-attempt time. On dual-stack hosts give
// the alternate family a chance before a black-holed route uses the whole
// request budget. No parallel connections or duplicate HTTP requests.
func dialResolved(ctx context.Context, network, port string, ips []net.IP, dial resolvedDial) (net.Conn, error) {
	ordered := interleaveIPs(ips)
	var failures []error
	for i, ip := range ordered {
		if err := ctx.Err(); err != nil { return nil, errors.Join(append(failures, err)...) }
		budget := 5 * time.Second
		if i+1 < len(ordered) {
			budget = time.Second
			if deadline, ok := ctx.Deadline(); ok {
				share := time.Until(deadline) / time.Duration(len(ordered)-i)
				if share < budget { budget = share }
			}
		}
		if budget <= 0 { return nil, errors.Join(append(failures, context.DeadlineExceeded)...) }
		attempt, cancel := context.WithTimeout(ctx, budget)
		conn, err := dial(attempt, network, net.JoinHostPort(ip.String(), port))
		cancel()
		if err == nil { return conn, nil }
		if conn != nil { _ = conn.Close() }
		family := "IPv6"
		if ip.To4() != nil { family = "IPv4" }
		failures = append(failures, fmt.Errorf("%s: %w", family, err))
	}
	if len(failures) == 0 { return nil, errors.New("target has no addresses") }
	return nil, errors.Join(failures...)
}
