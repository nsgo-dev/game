package nppa

import (
	"context"
	"errors"
	"sync"
)

const defaultMaxBufferedRecords = 4096

// BatchReporter buffers login/logout BehaviorRecords in memory and flushes them to NPPA in batches of up to MaxBehaviorBatchSize (128). It is safe for concurrent use.
type BatchReporter struct {
	client      *Client
	batchSize   int
	maxBuffered int

	mu      sync.Mutex
	pending []BehaviorRecord
}

// NewBatchReporter returns a BatchReporter targeting client. batchSize is clamped to [1, MaxBehaviorBatchSize] (0 defaults to MaxBehaviorBatchSize).
func NewBatchReporter(client *Client, batchSize int) *BatchReporter {
	if batchSize <= 0 || batchSize > MaxBehaviorBatchSize {
		batchSize = MaxBehaviorBatchSize
	}
	return &BatchReporter{
		client:      client,
		batchSize:   batchSize,
		maxBuffered: defaultMaxBufferedRecords,
	}
}

// Enqueue appends rec to the pending buffer. If the buffer exceeds its capacity, the oldest buffered record is dropped so memory stays bounded during extended upstream outages.
func (b *BatchReporter) Enqueue(rec BehaviorRecord) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.pending) >= b.maxBuffered {
		copy(b.pending, b.pending[1:])
		b.pending[len(b.pending)-1] = rec
		return
	}
	b.pending = append(b.pending, rec)
}

// Pending returns how many records are currently queued for delivery.
func (b *BatchReporter) Pending() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.pending)
}

// Flush sends all currently queued records in batches of up to batchSize. If a batch fails with a transient or upstream error, unsent records are placed back at the front of the queue (respecting buffer capacity) and the error is returned.
func (b *BatchReporter) Flush(ctx context.Context) error {
	if b == nil || b.client == nil {
		return ErrInvalidConfig
	}
	for {
		b.mu.Lock()
		if len(b.pending) == 0 {
			b.pending = nil
			b.mu.Unlock()
			return nil
		}
		n := min(b.batchSize, len(b.pending))
		batch := make([]BehaviorRecord, n)
		copy(batch, b.pending[:n])
		clear(b.pending[:n])
		b.pending = b.pending[n:]
		if len(b.pending) == 0 {
			b.pending = nil
		}
		b.mu.Unlock()

		if _, err := b.client.ReportBehavior(ctx, batch); err != nil {
			if !errors.Is(err, ErrInvalidInput) {
				b.requeueFront(batch)
			}
			return err
		}
	}
}

func (b *BatchReporter) requeueFront(batch []BehaviorRecord) {
	b.mu.Lock()
	defer b.mu.Unlock()
	combined := make([]BehaviorRecord, 0, len(batch)+len(b.pending))
	combined = append(combined, batch...)
	combined = append(combined, b.pending...)
	if len(combined) > b.maxBuffered {
		combined = combined[len(combined)-b.maxBuffered:]
	}
	b.pending = combined
}
