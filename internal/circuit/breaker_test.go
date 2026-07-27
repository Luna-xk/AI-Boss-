package circuit_test

import (
	"sync"
	"testing"

	"aijianli/internal/circuit"
)

func TestRecordFailureOpensAfterConsecutiveLimit(t *testing.T) {
	b := circuit.NewBreaker()
	const limit = 3

	for i := 1; i < limit; i++ {
		if opened := b.RecordFailure(limit); opened {
			t.Fatalf("failure %d should not open breaker", i)
		}
		if b.IsOpen() {
			t.Fatalf("breaker should stay closed after %d failures", i)
		}
	}

	if opened := b.RecordFailure(limit); !opened {
		t.Fatal("third consecutive failure should open breaker")
	}
	if !b.IsOpen() {
		t.Fatal("breaker should be open")
	}
	if b.Reason() != circuit.ReasonConsecutiveFailures {
		t.Fatalf("reason = %q, want %q", b.Reason(), circuit.ReasonConsecutiveFailures)
	}
}

func TestRecordSuccessResetsFailureCount(t *testing.T) {
	b := circuit.NewBreaker()
	const limit = 3

	b.RecordFailure(limit)
	b.RecordFailure(limit)
	b.RecordSuccess()

	for i := 1; i < limit; i++ {
		if opened := b.RecordFailure(limit); opened {
			t.Fatalf("failure %d after reset should not open breaker", i)
		}
	}
	if opened := b.RecordFailure(limit); !opened {
		t.Fatal("third failure after reset should open breaker")
	}
}

func TestOpenClose(t *testing.T) {
	b := circuit.NewBreaker()

	b.Open(circuit.ReasonCaptcha)
	if !b.IsOpen() {
		t.Fatal("expected open")
	}
	if b.Reason() != circuit.ReasonCaptcha {
		t.Fatalf("reason = %q, want %q", b.Reason(), circuit.ReasonCaptcha)
	}

	b.Close()
	if b.IsOpen() {
		t.Fatal("expected closed")
	}
	if b.Reason() != "" {
		t.Fatalf("reason after close = %q, want empty", b.Reason())
	}
}

func TestRiskReasonConstants(t *testing.T) {
	reasons := []string{
		circuit.ReasonCaptcha,
		circuit.ReasonRateLimit,
		circuit.ReasonLoginRequired,
		circuit.ReasonSelectorMissing,
	}
	for _, r := range reasons {
		b := circuit.NewBreaker()
		b.Open(r)
		if b.Reason() != r {
			t.Fatalf("Open(%q): reason = %q", r, b.Reason())
		}
	}
}

func TestRecordFailureConcurrent(t *testing.T) {
	b := circuit.NewBreaker()
	const limit = 3
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b.RecordFailure(limit)
		}()
	}
	wg.Wait()
	if !b.IsOpen() {
		t.Fatal("expected breaker open after concurrent failures")
	}
}
