package recovery

import (
	"context"
	"fmt"
	"os"
	"time"
)

// watch subscribes before capturing. The stream provides a ready event once
// its handlers are installed. Reconnects are bounded after a server restart.
func (d recovery) watch(ctx context.Context) error {
	var down time.Time
	backoff := time.Second
	for ctx.Err() == nil {
		connected, err := d.listen(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if connected || down.IsZero() {
			down = time.Now()
			backoff = time.Second
		}
		if time.Since(down) >= window {
			return fmt.Errorf("Rex stream unavailable: %w", err)
		}
		fmt.Fprintln(os.Stderr, "bront recovery:", err)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(backoff):
		}
		backoff = min(2*backoff, 15*time.Second)
	}
	return nil
}

func (d recovery) listen(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	events, done := d.client.Watch(ctx)
	alarm := time.NewTimer(15 * time.Second)
	defer alarm.Stop()
	connected, dirty := false, false
	for {
		select {
		case <-ctx.Done():
			return connected, ctx.Err()
		case err := <-done:
			return connected, err
		case _, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			if !dirty {
				alarm.Reset(300 * time.Millisecond)
				dirty = true
			}
		case <-alarm.C:
			if !connected && !dirty {
				return false, fmt.Errorf("watcher handshake timed out")
			}
			dirty = false
			st, err := d.client.Query(ctx)
			if err != nil {
				return connected, err
			}
			next, err := d.capture(ctx, st)
			if err != nil {
				return connected, err
			}
			led, err := d.store.Ledger()
			if err != nil {
				return connected, err
			}
			if led.ToInstance == st.InstanceID && !led.Done && (d.apply || !connected) {
				expiry, err := d.progress(ctx, st, led)
				if err != nil {
					return connected, err
				}
				if !expiry.IsZero() && (next.IsZero() || expiry.Before(next)) {
					next = expiry
				}
			}
			connected = true
			if !next.IsZero() {
				alarm.Reset(time.Until(next))
			}
		}
	}
}
