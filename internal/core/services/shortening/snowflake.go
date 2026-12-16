package shortening

import (
	"sync"
	"time"
)

const (
	Epoch = 1704067200000 // 2024-01-01 00:00:00 UTC

	TimestampBits   = 41
	SequenceNumBits = 23 // 8,388,608 IDs per ms
	MaxSequenceNum  = (1 << SequenceNumBits) - 1
)

type Snowflake struct {
	mu            sync.Mutex
	lastTimestamp int64
	sequenceNum   int64
}

func NewSnowflake() *Snowflake {
	return &Snowflake{
		lastTimestamp: time.Now().UnixMilli(),
	}
}

func (s *Snowflake) NextInt64() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	timestamp := time.Now().UnixMilli()
	if timestamp < s.lastTimestamp {
		timestamp = s.lastTimestamp
	}
	if timestamp == s.lastTimestamp {
		s.sequenceNum = (s.sequenceNum + 1) & MaxSequenceNum
		if s.sequenceNum == 0 {
			// Wait until next millisecond
			for timestamp <= s.lastTimestamp {
				timestamp = time.Now().UnixMilli()
			}
		}
	} else {
		s.sequenceNum = 0
	}

	s.lastTimestamp = timestamp
	snowflake := (timestamp - Epoch) | s.sequenceNum
	return snowflake
}
