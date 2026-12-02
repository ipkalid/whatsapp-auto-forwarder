package bridge

import (
	"path/filepath"
	"testing"
)

func TestStoreEnqueueDedupRetryAndStats(t *testing.T) {
	dir := t.TempDir()
	st, err := OpenStore(filepath.Join(dir, "test_bridge.db"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer st.Close()

	now := int64(1_700_000_000_000)

	id1, inserted, err := st.EnqueueIfNew("sms:abc", SourceSMS, "+1555", "hello", "📩 SMS from +1555\nhello", now)
	if err != nil || !inserted || id1 <= 0 {
		t.Fatalf("first enqueue failed: id=%d inserted=%v err=%v", id1, inserted, err)
	}

	// Duplicate key must be ignored.
	_, inserted2, err := st.EnqueueIfNew("sms:abc", SourceSMS, "+1555", "hello", "📩 SMS from +1555\nhello", now+1000)
	if err != nil || inserted2 {
		t.Fatalf("expected duplicate to be skipped: inserted=%v err=%v", inserted2, err)
	}

	id2, inserted3, err := st.EnqueueIfNew("wa:m1", SourceWhatsApp, "Alice", "hi", "💬 WhatsApp from Alice\nhi", now+2000)
	if err != nil || !inserted3 || id2 <= id1 {
		t.Fatalf("second enqueue failed: id=%d inserted=%v err=%v", id2, inserted3, err)
	}

	// FIFO order: id1 comes out first.
	item, _, err := st.NextDue(now + 2000)
	if err != nil || item == nil || item.ID != id1 {
		t.Fatalf("expected id1 next, got %+v err=%v", item, err)
	}

	if err := st.MarkSent(id1, now+3000); err != nil {
		t.Fatalf("MarkSent: %v", err)
	}

	// Simulate failure and backoff on id2.
	if err := st.MarkAttemptFailed(id2, "network down", now+3000, 2); err != nil {
		t.Fatalf("MarkAttemptFailed #1: %v", err)
	}
	// Not due immediately because backoff is 5s.
	dueNow, nextDue, err := st.NextDue(now + 4000)
	if err != nil || dueNow != nil || nextDue <= now+4000 {
		t.Fatalf("expected deferred retry, got item=%v nextDue=%d err=%v", dueNow, nextDue, err)
	}

	// Due after 5s backoff.
	dueLater, _, err := st.NextDue(now + 9000)
	if err != nil || dueLater == nil || dueLater.ID != id2 {
		t.Fatalf("expected id2 due after backoff, got %+v err=%v", dueLater, err)
	}

	// Second failure hits maxAttempts=2 -> permanently failed.
	if err := st.MarkAttemptFailed(id2, "still down", now+9000, 2); err != nil {
		t.Fatalf("MarkAttemptFailed #2: %v", err)
	}

	pending, sentSMS, sentWA, failed, err := st.Stats()
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if pending != 0 || sentSMS != 1 || sentWA != 0 || failed != 1 {
		t.Fatalf("unexpected stats: pending=%d sentSMS=%d sentWA=%d failed=%d", pending, sentSMS, sentWA, failed)
	}

	// RetryFailed should re-queue id2.
	requeued, err := st.RetryFailed(now + 10000)
	if err != nil || requeued != 1 {
		t.Fatalf("RetryFailed: count=%d err=%v", requeued, err)
	}
	dueAgain, _, err := st.NextDue(now + 10000)
	if err != nil || dueAgain == nil || dueAgain.ID != id2 {
		t.Fatalf("expected id2 due after RetryFailed, got %+v err=%v", dueAgain, err)
	}

	logs, err := st.RecentLogs(10)
	if err != nil || len(logs) != 2 || logs[0].ID != id2 {
		t.Fatalf("unexpected recent logs: %+v err=%v", logs, err)
	}
}
