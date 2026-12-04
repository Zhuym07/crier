package spool

import "errors"

// Submit sends one job. A network address goes straight to port 9100 on every
// platform; anything else is a Windows queue handled by submitLocal. A zero job
// id means no spooler job exists to query afterwards.
func Submit(name, document string, data []byte) (uint32, error) {
	if len(data) == 0 {
		return 0, errors.New("empty print job")
	}
	if addr, ok := Target(name); ok {
		if err := send(addr, data); err != nil {
			return 0, err
		}
		return 0, nil
	}
	return submitLocal(name, document, data)
}

// Print is Submit for callers that do not track the job.
func Print(name string, data []byte) error {
	_, err := Submit(name, "Crier", data)
	return err
}
