package bridge

import (
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestNormalizeAndValidatePhone(t *testing.T) {
	cases := []struct {
		in    string
		want  string
		valid bool
	}{
		{"+1 (555) 123-4567", "15551234567", true},
		{"00966 50 123 4567", "966501234567", true},
		{"+966-50-123-4567", "966501234567", true},
		{"123", "123", false},
		{"", "", false},
		{"+123456789012345678", "123456789012345678", false},
	}

	for _, tc := range cases {
		got := NormalizePhone(tc.in)
		if got != tc.want {
			t.Errorf("NormalizePhone(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if ValidatePhoneDigits(got) != tc.valid {
			t.Errorf("ValidatePhoneDigits(%q) = %v, want %v", got, ValidatePhoneDigits(got), tc.valid)
		}
	}
}

func TestFormatPairingCode(t *testing.T) {
	if got := FormatPairingCode("ab12cd34"); got != "AB12-CD34" {
		t.Fatalf("got %q, want AB12-CD34", got)
	}
	if got := FormatPairingCode("AB12-CD34"); got != "AB12-CD34" {
		t.Fatalf("got %q, want AB12-CD34", got)
	}
}

func TestShouldForwardWhatsApp(t *testing.T) {
	linkedAt := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	ownPhone := "15550001111"
	targetPhone := "15559998888"

	baseDirectEvt := func(msg *waE2E.Message) *events.Message {
		return &events.Message{
			Info: types.MessageInfo{
				MessageSource: types.MessageSource{
					Chat:     types.NewJID("15552223333", types.DefaultUserServer),
					Sender:   types.NewJID("15552223333", types.DefaultUserServer),
					IsFromMe: false,
					IsGroup:  false,
				},
				ID:        "MSG1",
				PushName:  "Alice",
				Timestamp: linkedAt.Add(5 * time.Minute),
			},
			Message: msg,
		}
	}

	t.Run("forwards plain direct text", func(t *testing.T) {
		evt := baseDirectEvt(&waE2E.Message{Conversation: proto.String("Hello from work!")})
		text, sender, ok, reason := ShouldForwardWhatsApp(evt, ownPhone, targetPhone, "", linkedAt)
		if !ok {
			t.Fatalf("expected ok, got rejected: %s", reason)
		}
		if text != "Hello from work!" {
			t.Fatalf("unexpected text: %q", text)
		}
		if sender != "Alice (+15552223333)" {
			t.Fatalf("unexpected sender: %q", sender)
		}
	})

	t.Run("forwards extended text with link", func(t *testing.T) {
		evt := baseDirectEvt(&waE2E.Message{
			ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text: proto.String("Check https://example.com please"),
			},
		})
		text, _, ok, reason := ShouldForwardWhatsApp(evt, ownPhone, targetPhone, "", linkedAt)
		if !ok {
			t.Fatalf("expected ok, got rejected: %s", reason)
		}
		if text != "Check https://example.com please" {
			t.Fatalf("unexpected text: %q", text)
		}
	})

	t.Run("skips group messages", func(t *testing.T) {
		evt := baseDirectEvt(&waE2E.Message{Conversation: proto.String("Group hello")})
		evt.Info.IsGroup = true
		evt.Info.Chat = types.NewJID("123456789", types.GroupServer)
		_, _, ok, reason := ShouldForwardWhatsApp(evt, ownPhone, targetPhone, "", linkedAt)
		if ok || reason != "group_or_broadcast" {
			t.Fatalf("expected group_or_broadcast rejection, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("skips status broadcasts and newsletters", func(t *testing.T) {
		evt := baseDirectEvt(&waE2E.Message{Conversation: proto.String("Status update")})
		evt.Info.Chat = types.NewJID("status", types.BroadcastServer)
		_, _, ok, _ := ShouldForwardWhatsApp(evt, ownPhone, targetPhone, "", linkedAt)
		if ok {
			t.Fatalf("expected broadcast to be skipped")
		}

		evt2 := baseDirectEvt(&waE2E.Message{Conversation: proto.String("Channel post")})
		evt2.Info.Chat = types.NewJID("12345", types.NewsletterServer)
		_, _, ok, _ = ShouldForwardWhatsApp(evt2, ownPhone, targetPhone, "", linkedAt)
		if ok {
			t.Fatalf("expected newsletter to be skipped")
		}
	})

	t.Run("skips outgoing messages", func(t *testing.T) {
		evt := baseDirectEvt(&waE2E.Message{Conversation: proto.String("My reply")})
		evt.Info.IsFromMe = true
		_, _, ok, reason := ShouldForwardWhatsApp(evt, ownPhone, targetPhone, "", linkedAt)
		if ok || reason != "from_me" {
			t.Fatalf("expected from_me, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("skips messages from target number via PN and LID", func(t *testing.T) {
		evt := baseDirectEvt(&waE2E.Message{Conversation: proto.String("Ping from other phone")})
		evt.Info.Sender = types.NewJID(targetPhone, types.DefaultUserServer)
		evt.Info.Chat = types.NewJID(targetPhone, types.DefaultUserServer)
		_, _, ok, reason := ShouldForwardWhatsApp(evt, ownPhone, targetPhone, "", linkedAt)
		if ok || reason != "from_target_loop_prevention" {
			t.Fatalf("expected loop prevention, got ok=%v reason=%q", ok, reason)
		}

		// LID sender resolved to target phone.
		evtLID := baseDirectEvt(&waE2E.Message{Conversation: proto.String("LID ping from other phone")})
		evtLID.Info.Sender = types.NewJID("999999999999", types.HiddenUserServer)
		evtLID.Info.Chat = types.NewJID("999999999999", types.HiddenUserServer)
		_, _, ok, reason = ShouldForwardWhatsApp(evtLID, ownPhone, targetPhone, targetPhone, linkedAt)
		if ok || reason != "from_target_loop_prevention" {
			t.Fatalf("expected LID loop prevention, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("skips media even with captions", func(t *testing.T) {
		mediaMsgs := []*waE2E.Message{
			{ImageMessage: &waE2E.ImageMessage{Caption: proto.String("photo caption")}},
			{VideoMessage: &waE2E.VideoMessage{Caption: proto.String("video caption")}},
			{AudioMessage: &waE2E.AudioMessage{}},
			{DocumentMessage: &waE2E.DocumentMessage{Caption: proto.String("doc.pdf")}},
			{StickerMessage: &waE2E.StickerMessage{}},
			{LocationMessage: &waE2E.LocationMessage{}},
			{ReactionMessage: &waE2E.ReactionMessage{Text: proto.String("👍")}},
		}
		for i, m := range mediaMsgs {
			evt := baseDirectEvt(m)
			if _, _, ok, _ := ShouldForwardWhatsApp(evt, ownPhone, targetPhone, "", linkedAt); ok {
				t.Fatalf("case %d: expected media message to be skipped", i)
			}
		}
	})

	t.Run("skips history sync and pre-link backlog", func(t *testing.T) {
		evtHistory := baseDirectEvt(&waE2E.Message{Conversation: proto.String("Old history")})
		evtHistory.SourceWebMsg = &waWeb.WebMessageInfo{}
		if _, _, ok, reason := ShouldForwardWhatsApp(evtHistory, ownPhone, targetPhone, "", linkedAt); ok || reason != "history_sync" {
			t.Fatalf("expected history_sync, got ok=%v reason=%q", ok, reason)
		}

		evtOld := baseDirectEvt(&waE2E.Message{Conversation: proto.String("Yesterday")})
		evtOld.Info.Timestamp = linkedAt.Add(-30 * time.Minute)
		if _, _, ok, reason := ShouldForwardWhatsApp(evtOld, ownPhone, targetPhone, "", linkedAt); ok || reason != "older_than_link_time" {
			t.Fatalf("expected older_than_link_time, got ok=%v reason=%q", ok, reason)
		}
	})

	t.Run("resolves LID sender phone cleanly for display", func(t *testing.T) {
		evt := baseDirectEvt(&waE2E.Message{Conversation: proto.String("Hey via LID")})
		evt.Info.Sender = types.NewJID("2222222222", types.HiddenUserServer)
		evt.Info.Chat = types.NewJID("2222222222", types.HiddenUserServer)
		evt.Info.PushName = "Bob"
		_, label, ok, reason := ShouldForwardWhatsApp(evt, ownPhone, targetPhone, "15554443333", linkedAt)
		if !ok {
			t.Fatalf("expected ok, got %s", reason)
		}
		if label != "Bob (+15554443333)" {
			t.Fatalf("unexpected label: %q", label)
		}
	})
}

func TestFormattersAndTruncate(t *testing.T) {
	sms := FormatSMSMessage("+15551234567", "Your OTP is 987654")
	if sms != "📩 SMS from +15551234567\nYour OTP is 987654" {
		t.Fatalf("unexpected SMS format: %q", sms)
	}

	wa := FormatWhatsAppMessage("Alice (+15552223333)", "On my way!")
	if wa != "💬 WhatsApp from Alice (+15552223333)\nOn my way!" {
		t.Fatalf("unexpected WA format: %q", wa)
	}

	trunc := TruncatePreview("مرحبا 👋 عالم   جميل", 10)
	if trunc != "مرحبا 👋 ع…" {
		t.Fatalf("unexpected unicode truncation: %q", trunc)
	}
}
