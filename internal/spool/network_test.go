package spool

import (
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

func TestTargetRecognisesNetworkAddresses(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"192.168.31.121", "192.168.31.121:9100", true},
		{"192.168.31.121:9100", "192.168.31.121:9100", true},
		{"192.168.31.121:19100", "192.168.31.121:19100", true},
		{"tcp://192.168.31.121", "192.168.31.121:9100", true},
		{"tcp://printer.local:9200", "printer.local:9200", true},
		{"Xprinter XP-58", "", false},
		{"XP-80C", "", false},
		{"printer.local", "", false},
		{"192.168.31.121:abc", "", false},
		{"192.168.31.121:99999", "", false},
		{"tcp://", "", false},
		{"  ", "", false},
	}
	for _, tc := range cases {
		got, ok := Target(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("Target(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

// TestSubmitWritesNetworkJob opens a listener and checks the whole ticket
// payload arrives, which is what a direct 9100 print has to guarantee.
func TestSubmitWritesNetworkJob(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot listen: %v", err)
	}
	defer listener.Close()

	received := make(chan []byte, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			received <- nil
			return
		}
		defer conn.Close()
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		data, _ := io.ReadAll(conn)
		received <- data
	}()

	payload := []byte{27, 64, 'h', 'i', 10, 29, 86, 66, 0}
	id, err := Submit(listener.Addr().String(), "Crier test", payload)
	if err != nil {
		t.Fatal(err)
	}
	if id != 0 {
		t.Fatalf("network job id = %d, want 0 (no spooler job)", id)
	}
	select {
	case got := <-received:
		if string(got) != string(payload) {
			t.Fatalf("printer received % x, want % x", got, payload)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("printer connection never delivered data")
	}
}

func TestSubmitReportsUnreachablePrinter(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot listen: %v", err)
	}
	addr := listener.Addr().String()
	listener.Close() // closed port: the write must fail loudly, not silently.

	if _, err := Submit(addr, "Crier test", []byte{27, 64, 10}); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("unreachable printer error = %v, want ErrUnreachable", err)
	}
}
