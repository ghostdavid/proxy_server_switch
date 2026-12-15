package core

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestSlowNotificationCoalescesWithoutBlockingWrites(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	failure := errors.New("notification failed")
	n := notifier{send: func() error {
		if calls.Add(1) == 1 {
			close(started)
			<-release
			return nil
		}
		return failure
	}}
	first := n.request()
	<-started
	if err := first.wait(0); !errors.Is(err, ErrNotificationPending) {
		t.Errorf("slow notification: %v", err)
	}
	second := n.request()
	for range 100 {
		if n.request() != second {
			t.Error("unbounded pending queue")
		}
	}
	close(release)
	if err := first.wait(time.Second); err != nil {
		t.Fatal(err)
	}
	if err := second.wait(time.Second); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls: %d", calls.Load())
	}
}
