package util

import (
	"io"
	"os"
	"strings"
	"sync"
	"testing"
)

func TestAddCIDRAndMatch(t *testing.T) {
	tree := NewCIDRTree()

	// Add test CIDRs
	tree.AddCIDR("2600:1f13:a0d:a700::/56")
	tree.AddCIDR("192.168.1.0/24")
	tree.AddCIDR("4.145.74.52/30")

	// Test cases
	tests := []struct {
		ip          string
		expected    bool
		description string
	}{
		{"2600:1f13:a0d:a700:0:0:0:1", true, "IPv6 address within CIDR"},
		{"2600:1f13:a0d:a700::1", true, "IPv6 address within CIDR"},
		{"2600:1f13:b0d:a700::1", false, "IPv6 address outside CIDR"},
		{"192.168.1.100", true, "IPv4 address within CIDR"},
		{"192.168.2.1", false, "IPv4 address outside CIDR"},
		{"invalid-ip", false, "Invalid IP format"},
		{"::ffff:192.168.1.1", true, "IPv4-mapped IPv6 address within CIDR"},
		{"4.145.74.53", true, "Simple test"},
	}

	// Execute tests
	for _, test := range tests {
		result := tree.Match(test.ip)
		if result != test.expected {
			t.Errorf("Failed: %s - got %v, expected %v", test.description, result, test.expected)
		}
	}
}

func TestAddCIDRInvalidReturnsErrorWithoutStdout(t *testing.T) {
	tree := NewCIDRTree()

	stdout := captureStdout(t, func() {
		err := tree.AddCIDR("invalid-cidr")
		if err == nil {
			t.Fatal("AddCIDR() error = nil, want error")
		}
		if !strings.Contains(err.Error(), "invalid CIDR") {
			t.Fatalf("AddCIDR() error = %q, want invalid CIDR context", err.Error())
		}
	})

	if stdout != "" {
		t.Fatalf("AddCIDR() wrote to stdout: %q", stdout)
	}
}

type captureResult struct {
	output string
	err    error
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create pipe: %v", err)
	}

	origStdout := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = origStdout }()

	var closeOnce sync.Once
	var closeErr error
	closeWriter := func() {
		closeOnce.Do(func() {
			closeErr = w.Close()
		})
	}
	defer closeWriter()

	done := make(chan captureResult, 1)
	go func() {
		out, err := io.ReadAll(r)
		done <- captureResult{output: string(out), err: err}
	}()

	fn()
	closeWriter()
	if closeErr != nil {
		t.Fatalf("failed to close captured stdout: %v", closeErr)
	}

	result := <-done
	if result.err != nil {
		t.Fatalf("failed to read captured stdout: %v", result.err)
	}
	return result.output
}

func TestCIDRTreeOverlappingPrefixes(t *testing.T) {
	for _, tc := range []struct {
		broad, narrow              string
		first, last, before, after string
	}{
		{"192.0.2.0/24", "192.0.2.128/25", "192.0.2.0", "192.0.2.255", "192.0.1.255", "192.0.3.0"},
		{"2001:db8::/120", "2001:db8::80/121", "2001:db8::", "2001:db8::ff", "2001:db7:ffff:ffff:ffff:ffff:ffff:ffff", "2001:db8::100"},
	} {
		for _, prefixes := range [][2]string{{tc.broad, tc.narrow}, {tc.narrow, tc.broad}} {
			tree := NewCIDRTree()
			for _, prefix := range prefixes {
				if err := tree.AddCIDR(prefix); err != nil {
					t.Fatal(err)
				}
			}
			for ip, want := range map[string]bool{tc.first: true, tc.last: true, tc.before: false, tc.after: false} {
				if got := tree.Match(ip); got != want {
					t.Errorf("prefixes %v: Match(%q) = %v, want %v", prefixes, ip, got, want)
				}
			}
		}
	}
}
