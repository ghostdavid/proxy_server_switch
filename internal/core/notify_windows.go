package core

import (
	"sync"
	"time"
)

const notificationWait = 250 * time.Millisecond

type notification struct {
	done chan struct{}
	err  error
}

type notifier struct {
	mu      sync.Mutex
	running bool
	pending *notification
	send    func() error
}

// Only notifications may outlive a switch. Writes and readback stay serial.
func (n *notifier) request() *notification {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.pending == nil {
		n.pending = &notification{done: make(chan struct{})}
	}
	if !n.running {
		n.running = true
		go n.drain()
	}
	return n.pending
}

func (n *notifier) drain() {
	for {
		n.mu.Lock()
		job := n.pending
		if job == nil {
			n.running = false
			n.mu.Unlock()
			return
		}
		n.pending = nil
		n.mu.Unlock()
		job.err = n.send()
		close(job.done)
	}
}

func (job *notification) wait(timeout time.Duration) error {
	select {
	case <-job.done:
		return job.err
	case <-time.After(timeout):
		return ErrNotificationPending
	}
}
