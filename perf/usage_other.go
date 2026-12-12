//go:build !unix

package perf

func readUsage() (Usage, bool) { return Usage{}, false }

func maxRSS(any) int64 { return 0 }
