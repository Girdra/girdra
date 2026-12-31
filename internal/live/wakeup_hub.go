package live

import (
	"errors"
	"sync"
)

var ErrWakeupHubClosed = errors.New("live wakeup hub is closed")

// WakeupHub fans journal sequence notifications out to subscribers in the same
// owner and workspace. Notifications are hints only: consumers must read the
// durable journal from their own sequence cursor to obtain event data.
type WakeupHub struct {
	mu          sync.Mutex
	subscribers map[*wakeupSubscriber]struct{}
	buffer      int
	closed      bool
}

type wakeupSubscriber struct {
	ownerID     string
	workspaceID string
	ch          chan uint64
}

// WakeupSubscription receives sequence cursors that indicate the durable
// journal may have advanced. The cursor is not an event payload.
type WakeupSubscription struct {
	Events <-chan uint64
	cancel func()
}

// Close unregisters a subscription and is safe to call more than once.
func (s *WakeupSubscription) Close() {
	if s != nil && s.cancel != nil {
		s.cancel()
	}
}

// NewWakeupHub creates an in-memory hub with a bounded buffer per subscriber.
// A buffer size below one is normalized to one.
func NewWakeupHub(subscriberBuffer int) *WakeupHub {
	if subscriberBuffer < 1 {
		subscriberBuffer = 1
	}

	return &WakeupHub{
		subscribers: make(map[*wakeupSubscriber]struct{}),
		buffer:      subscriberBuffer,
	}
}

// Subscribers counts the attached subscribers.
func (h *WakeupHub) Subscribers() int {
	h.mu.Lock()
	defer h.mu.Unlock()

	return len(h.subscribers)
}

// Publish validates a committed journal event and notifies matching
// owner/workspace subscribers with its sequence cursor. Slow subscribers are
// disconnected rather than allowed to block publishers.
func (h *WakeupHub) Publish(event JournalEvent) error {
	if err := event.Validate(); err != nil {
		return err
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed {
		return ErrWakeupHubClosed
	}

	for subscriber := range h.subscribers {
		if subscriber.ownerID != event.OwnerID || subscriber.workspaceID != event.WorkspaceID {
			continue
		}

		select {
		case subscriber.ch <- event.Seq:
		default:
			delete(h.subscribers, subscriber)
			close(subscriber.ch)
		}
	}

	return nil
}

// Subscribe registers an owner/workspace-scoped subscriber. If the hub has
// already closed, the returned subscription's channel is closed immediately.
func (h *WakeupHub) Subscribe(ownerID, workspaceID string) *WakeupSubscription {
	h.mu.Lock()
	defer h.mu.Unlock()

	subscriber := &wakeupSubscriber{
		ownerID:     ownerID,
		workspaceID: workspaceID,
		ch:          make(chan uint64, h.buffer),
	}
	if h.closed {
		close(subscriber.ch)

		return &WakeupSubscription{Events: subscriber.ch}
	}

	h.subscribers[subscriber] = struct{}{}

	return &WakeupSubscription{
		Events: subscriber.ch,
		cancel: func() {
			h.mu.Lock()
			defer h.mu.Unlock()

			if _, ok := h.subscribers[subscriber]; ok {
				delete(h.subscribers, subscriber)
				close(subscriber.ch)
			}
		},
	}
}

// Close shuts down the hub and all active subscriptions. It is safe to call
// repeatedly and may race with Publish, Subscribe, or subscription Close.
func (h *WakeupHub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed {
		return
	}

	h.closed = true
	for subscriber := range h.subscribers {
		delete(h.subscribers, subscriber)
		close(subscriber.ch)
	}
}
