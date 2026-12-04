package crier

import "testing"

// TestFinishingDefaultsKeepOldBehaviour makes sure a settings file written
// before these options existed still cuts tickets and stays silent.
func TestFinishingDefaultsKeepOldBehaviour(t *testing.T) {
	s := testService(t)
	cfg := s.Config()
	if !cfg.CutterEnabled() {
		t.Fatal("cutter must default to on")
	}
	if cfg.BeeperEnabled() {
		t.Fatal("beeper must default to off")
	}
	opts := s.printOptions()
	if !opts.Cut || opts.Beep {
		t.Fatalf("default print options = %+v", opts)
	}
}

// TestFinishingOptionsRoundTrip checks the two switches survive Save and reload.
func TestFinishingOptionsRoundTrip(t *testing.T) {
	s := testService(t)
	cfg := s.Config()
	off := false
	on := true
	cfg.Cutter, cfg.Beeper = &off, &on
	if err := s.Save(cfg); err != nil {
		t.Fatal(err)
	}
	opts := s.printOptions()
	if opts.Cut || !opts.Beep {
		t.Fatalf("saved print options = %+v", opts)
	}
}
