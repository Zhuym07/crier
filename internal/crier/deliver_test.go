package crier

import (
	"io"
	"net"
	"testing"
	"time"
)

// offlineTarget returns an address that is guaranteed to refuse connections.
func offlineTarget(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot listen: %v", err)
	}
	addr := listener.Addr().String()
	listener.Close()
	return addr
}

func TestDeliverKeepsQueuedJobsWhenPrinterIsOffline(t *testing.T) {
	addr := offlineTarget(t)
	s := testService(t)
	s.config = Config{SetupDone: true, Printer: addr}
	s.queue.Items = []queueItem{
		{Entry: Entry{ID: "m1", Title: "第一张", State: "pending"}, Data: []byte{27, 64, '\n'}},
		{Entry: Entry{ID: "m2", Title: "第二张", State: "pending"}, Data: []byte{27, 64, '\n', '\n'}},
	}

	if err := s.deliver(addr, 10); err == nil {
		t.Fatal("an offline printer must report an error")
	}
	for _, job := range s.queue.Items {
		if job.State != "pending" {
			t.Fatalf("%s state = %q, want pending so it is retried", job.ID, job.State)
		}
		if len(job.Data) == 0 {
			t.Fatalf("%s lost its ticket data", job.ID)
		}
	}
}

func TestDeliverDrainsQueueOncePrinterIsBack(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot listen: %v", err)
	}
	defer listener.Close()
	addr := listener.Addr().String()

	received := make(chan int, 2)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			data, _ := io.ReadAll(conn)
			conn.Close()
			received <- len(data)
		}
	}()

	s := testService(t)
	s.config = Config{SetupDone: true, Printer: addr}
	s.queue.Items = []queueItem{
		{Entry: Entry{ID: "m1", State: "pending"}, Data: []byte{27, 64, 1}},
		{Entry: Entry{ID: "m2", State: "pending"}, Data: []byte{27, 64, 2}},
	}
	if err := s.deliver(addr, 10); err != nil {
		t.Fatal(err)
	}
	for _, job := range s.queue.Items {
		if job.State != "printed" {
			t.Fatalf("%s state = %q, want printed", job.ID, job.State)
		}
		if job.Data != nil {
			t.Fatalf("%s still holds printed bytes", job.ID)
		}
	}
	for i := 0; i < 2; i++ {
		select {
		case n := <-received:
			if n == 0 {
				t.Fatal("printer received an empty job")
			}
		case <-time.After(6 * time.Second):
			t.Fatal("printer did not receive both tickets")
		}
	}
}
