package defaultengine

import (
	"context"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"
)

func TestIsTransientLLMError(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{&net.DNSError{Err: "server misbehaving", Name: "api.z.ai", Server: "127.0.0.11:53"}, true},
		{&net.DNSError{Err: "no such host", Name: "api.z.ai", IsNotFound: true}, true},
		{fmt.Errorf(`Post "https://api.z.ai/api/paas/v4/chat/completions": 503 Service Unavailable`), true},
		{fmt.Errorf(`POST "https://x/v1/chat/completions": 429 Too Many Requests`), true},
		{errors.New("read tcp: connection reset by peer"), true},
		{errors.New("unexpected EOF"), true},
		{fmt.Errorf(`POST "https://openrouter.ai/api/v1/chat/completions": 404 Not Found`), false},
		{fmt.Errorf(`POST "https://x/v1/chat/completions": 400 Bad Request`), false},
		{context.Canceled, false},
		{context.DeadlineExceeded, false},
		{nil, false},
	}
	for _, c := range cases {
		if got := isTransientLLMError(c.err); got != c.want {
			t.Errorf("isTransientLLMError(%v) = %v, want %v", c.err, got, c.want)
		}
	}
}

func TestWithTransientRetryRetriesThenSucceeds(t *testing.T) {
	old := transientRetryDelays
	transientRetryDelays = []time.Duration{time.Millisecond, time.Millisecond}
	defer func() { transientRetryDelays = old }()

	calls := 0
	got, err := withTransientRetry(context.Background(), "test", func() (int, error) {
		calls++
		if calls < 3 {
			return 0, &net.DNSError{Err: "server misbehaving", Name: "api.z.ai"}
		}
		return 42, nil
	})
	if err != nil || got != 42 || calls != 3 {
		t.Fatalf("got %d, %v after %d calls; want 42, nil after 3", got, err, calls)
	}

	// Permanent errors are not retried.
	calls = 0
	_, err = withTransientRetry(context.Background(), "test", func() (int, error) {
		calls++
		return 0, fmt.Errorf(`POST "https://x": 404 Not Found`)
	})
	if err == nil || calls != 1 {
		t.Fatalf("permanent error retried: calls=%d err=%v", calls, err)
	}

	// A canceled context stops the retries.
	calls = 0
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = withTransientRetry(ctx, "test", func() (int, error) {
		calls++
		return 0, &net.DNSError{Err: "server misbehaving", Name: "api.z.ai"}
	})
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("canceled context: calls=%d err=%v", calls, err)
	}
}
