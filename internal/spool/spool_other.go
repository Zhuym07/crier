//go:build !windows

package spool

import "errors"

// List reports no local queues: only the Windows spooler exposes installed
// printers, so on other platforms a printer is always configured by IP.
func List() ([]string, error) { return nil, nil }

func submitLocal(_, _ string, _ []byte) (uint32, error) {
	return 0, errors.New("只有 Windows 支持本机打印队列，请填写打印机 IP 走网口打印")
}

// ReportedPrinted has no spooler to inspect, so nothing is tracked.
func ReportedPrinted(string, uint32, string) (bool, bool) { return false, false }
