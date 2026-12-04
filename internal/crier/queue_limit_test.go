package crier

import (
	"net"
	"testing"
)

func TestTrimPendingKeepsNewestTickets(t *testing.T) {
	s := testService(t)
	s.queue.Items = []queueItem{
		{Entry: Entry{ID: "old-1", State: "pending"}, Data: []byte{1}},
		{Entry: Entry{ID: "old-2", State: "pending"}, Data: []byte{2}},
		{Entry: Entry{ID: "new-1", State: "pending"}, Data: []byte{3}},
		{Entry: Entry{ID: "done", State: "printed"}},
	}
	if err := s.trimPending(2); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"old-1": "dropped", "old-2": "pending", "new-1": "pending", "done": "printed"}
	for _, job := range s.queue.Items {
		if job.State != want[job.ID] {
			t.Fatalf("%s state = %q, want %q", job.ID, job.State, want[job.ID])
		}
		if job.State == "dropped" && job.Data != nil {
			t.Fatalf("%s kept its bytes after being dropped", job.ID)
		}
	}
	// Dropped entries stay in the queue so the same message is not fetched and
	// printed again on the next poll.
	if len(s.queue.Items) != 4 {
		t.Fatalf("queue holds %d items, want the dropped ones retained", len(s.queue.Items))
	}
}

func TestDeliverPrintsAtMostQueueLimit(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot listen: %v", err)
	}
	defer listener.Close()
	addr := listener.Addr().String()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()

	s := testService(t)
	s.config = Config{SetupDone: true, Printer: addr}
	s.queue.Items = []queueItem{
		{Entry: Entry{ID: "a", State: "pending"}, Data: []byte{1}},
		{Entry: Entry{ID: "b", State: "pending"}, Data: []byte{2}},
		{Entry: Entry{ID: "c", State: "pending"}, Data: []byte{3}},
	}
	if err := s.deliver(addr, 2); err != nil {
		t.Fatal(err)
	}
	states := map[string]string{}
	for _, job := range s.queue.Items {
		states[job.ID] = job.State
	}
	if states["a"] != "dropped" {
		t.Fatalf("oldest ticket state = %q, want dropped", states["a"])
	}
	if states["b"] != "printed" || states["c"] != "printed" {
		t.Fatalf("newest tickets = %q/%q, want both printed", states["b"], states["c"])
	}
}

func TestQueueLimitDefaultsAndValidation(t *testing.T) {
	if got := (Config{}).QueueLimitValue(); got != DefaultQueueLimit {
		t.Fatalf("default queue limit = %d, want %d", got, DefaultQueueLimit)
	}
	s := testService(t)
	cfg := s.Config()
	cfg.QueueLimit = 3
	if err := s.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if got := s.Config().QueueLimitValue(); got != 3 {
		t.Fatalf("saved queue limit = %d, want 3", got)
	}
	cfg.QueueLimit = 0
	if err := s.Save(cfg); err != nil {
		t.Fatalf("zero must mean default, got %v", err)
	}
	cfg.QueueLimit = 101
	if err := s.Save(cfg); err == nil {
		t.Fatal("queue limit above 100 must be rejected")
	}
}
