package bridge

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestEngineSMSAndWhatsAppForwardingPipeline(t *testing.T) {
	dir := t.TempDir()
	eng := NewEngine()

	var mu sync.Mutex
	type sentMsg struct {
		target string
		text   string
	}
	var delivered []sentMsg
	failFirst := true
	deliveredCh := make(chan sentMsg, 10)

	eng.sendFn = func(ctx context.Context, targetPhoneDigits string, text string) error {
		mu.Lock()
		defer mu.Unlock()
		if failFirst {
			failFirst = false
			return errors.New("temporary offline")
		}
		m := sentMsg{target: targetPhoneDigits, text: text}
		delivered = append(delivered, m)
		deliveredCh <- m
		return nil
	}

	cfg := Config{
		TargetPhone:     "+1 (555) 999-8888",
		ForwardSMS:      true,
		ForwardWhatsApp: true,
	}
	if err := eng.Start(dir, cfg); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer eng.Stop()

	// 1. Enqueue SMS (with duplicate broadcast check).
	nowMs := time.Now().UnixMilli()
	ins1, err := eng.EnqueueSMS("+15551112222", "Bank code: 445566", nowMs)
	if err != nil || !ins1 {
		t.Fatalf("EnqueueSMS #1 failed: inserted=%v err=%v", ins1, err)
	}
	insDup, err := eng.EnqueueSMS("+15551112222", "Bank code: 445566", nowMs+200)
	if err != nil || insDup {
		t.Fatalf("duplicate SMS should be suppressed: inserted=%v err=%v", insDup, err)
	}

	// First attempt fails transiently, retry succeeds after 5s backoff.
	// Wait up to 8 seconds for delivery after retry.
	select {
	case msg := <-deliveredCh:
		if msg.target != "15559998888" {
			t.Fatalf("wrong target: %q", msg.target)
		}
		want := "📩 SMS from +15551112222\nBank code: 445566"
		if msg.text != want {
			t.Fatalf("wrong SMS text:\ngot:  %q\nwant: %q", msg.text, want)
		}
	case <-time.After(9 * time.Second):
		t.Fatalf("timed out waiting for retried SMS delivery; snapshot=%+v", eng.StateSnapshot())
	}

	// 2. Inject incoming WhatsApp DM text -> should forward.
	eng.handleIncomingWhatsApp(&events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{
				Chat:   types.NewJID("15553334444", types.DefaultUserServer),
				Sender: types.NewJID("15553334444", types.DefaultUserServer),
			},
			ID:        "WA-DM-1",
			PushName:  "Sara",
			Timestamp: time.Now(),
		},
		Message: &waE2E.Message{Conversation: proto.String("Call me back")},
	})

	// 3. Inject group + media + target-phone loop -> all must be ignored.
	eng.handleIncomingWhatsApp(&events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{
				Chat:    types.NewJID("123456", types.GroupServer),
				Sender:  types.NewJID("15553334444", types.DefaultUserServer),
				IsGroup: true,
			},
			ID:        "WA-GRP-1",
			Timestamp: time.Now(),
		},
		Message: &waE2E.Message{Conversation: proto.String("Group chatter")},
	})
	eng.handleIncomingWhatsApp(&events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{
				Chat:   types.NewJID("15553334444", types.DefaultUserServer),
				Sender: types.NewJID("15553334444", types.DefaultUserServer),
			},
			ID:        "WA-IMG-1",
			Timestamp: time.Now(),
		},
		Message: &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: proto.String("Pic")}},
	})
	eng.handleIncomingWhatsApp(&events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{
				Chat:   types.NewJID("15559998888", types.DefaultUserServer),
				Sender: types.NewJID("15559998888", types.DefaultUserServer),
			},
			ID:        "WA-LOOP-1",
			Timestamp: time.Now(),
		},
		Message: &waE2E.Message{Conversation: proto.String("Message from destination phone")},
	})

	select {
	case msg := <-deliveredCh:
		want := "💬 WhatsApp from Sara (+15553334444)\nCall me back"
		if msg.text != want {
			t.Fatalf("wrong WA text:\ngot:  %q\nwant: %q", msg.text, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for WA DM delivery")
	}

	// Ensure no extra filtered messages were delivered.
	time.Sleep(250 * time.Millisecond)
	mu.Lock()
	total := len(delivered)
	mu.Unlock()
	if total != 2 {
		t.Fatalf("expected exactly 2 delivered messages (1 SMS + 1 WA DM), got %d", total)
	}

	snap := eng.StateSnapshot()
	if snap.SentSMSCount != 1 || snap.SentWACount != 1 || snap.PendingCount != 0 || snap.FailedCount != 0 {
		t.Fatalf("unexpected snapshot stats: %+v", snap)
	}
}
