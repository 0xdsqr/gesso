//go:build !darwin && !linux

package perf

import (
	"errors"
	"time"
)

func processStart() (time.Time, error) { return time.Time{}, errors.ErrUnsupported }
