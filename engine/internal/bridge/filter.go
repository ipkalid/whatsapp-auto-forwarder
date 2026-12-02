package bridge

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// ExtractPlainText extracts strictly plain text from a WhatsApp message.
// Media messages (even with captions), stickers, polls, contacts, locations,
// reactions, and protocol messages intentionally return ("", false).
func ExtractPlainText(msg *waE2E.Message) (string, bool) {
	if msg == nil {
		return "", false
	}

	// Reject any media or non-text payload explicitly.
	if msg.GetImageMessage() != nil ||
		msg.GetVideoMessage() != nil ||
		msg.GetAudioMessage() != nil ||
		msg.GetDocumentMessage() != nil ||
		msg.GetStickerMessage() != nil ||
		msg.GetPtvMessage() != nil ||
		msg.GetInstantImageMessage() != nil ||
		msg.GetInstantVideoMessage() != nil ||
		msg.GetContactMessage() != nil ||
		msg.GetContactsArrayMessage() != nil ||
		msg.GetLocationMessage() != nil ||
		msg.GetLiveLocationMessage() != nil ||
		msg.GetReactionMessage() != nil ||
		msg.GetEncReactionMessage() != nil ||
		msg.GetPollCreationMessage() != nil ||
		msg.GetPollCreationMessageV2() != nil ||
		msg.GetPollCreationMessageV3() != nil ||
		msg.GetPollUpdateMessage() != nil ||
		msg.GetProtocolMessage() != nil ||
		msg.GetCall() != nil {
		return "", false
	}

	if conv := strings.TrimSpace(msg.GetConversation()); conv != "" {
		return conv, true
	}
	if ext := msg.GetExtendedTextMessage(); ext != nil {
		if text := strings.TrimSpace(ext.GetText()); text != "" {
			return text, true
		}
	}

	return "", false
}

// IsSupportedDirectChatServer returns true only for 1-to-1 user chats (PN or LID).
func IsSupportedDirectChatServer(server string) bool {
	return server == types.DefaultUserServer ||
		server == types.HiddenUserServer ||
		server == types.LegacyUserServer
}

// ShouldForwardWhatsApp enforces minimal one-way forwarding rules:
// - Incoming direct chats only (skip groups, broadcasts, channels, bots, system chats)
// - Plain text only (skip media, stickers, view-once, edits, history sync)
// - Loop prevention (skip outgoing, own number, and destination target number)
func ShouldForwardWhatsApp(
	evt *events.Message,
	ownPhoneDigits string,
	targetPhoneDigits string,
	resolvedSenderPhoneDigits string,
	linkedAt time.Time,
) (text string, senderLabel string, ok bool, reason string) {
	if evt == nil || evt.Message == nil {
		return "", "", false, "empty"
	}

	if evt.SourceWebMsg != nil {
		return "", "", false, "history_sync"
	}

	if evt.Info.IsFromMe || evt.Info.DeviceSentMeta != nil {
		return "", "", false, "from_me"
	}

	if evt.Info.IsGroup || evt.Info.IsIncomingBroadcast() {
		return "", "", false, "group_or_broadcast"
	}

	if !IsSupportedDirectChatServer(evt.Info.Chat.Server) {
		return "", "", false, "unsupported_chat_server"
	}

	// Skip official WhatsApp PSA / system notifications (user "0").
	if evt.Info.Chat.User == "0" || evt.Info.Sender.User == "0" || evt.Info.Sender.IsBot() || evt.Info.Chat.IsBot() {
		return "", "", false, "system_or_bot"
	}

	if evt.IsViewOnce || evt.IsViewOnceV2 || evt.IsViewOnceV2Extension ||
		evt.IsDocumentWithCaption || evt.IsLottieSticker || evt.IsAudioSticker ||
		evt.IsEdit || evt.IsBotInvoke {
		return "", "", false, "non_text_wrapper"
	}

	// Skip backlog messages created before this device was linked (with a 2-minute clock skew grace window).
	if !linkedAt.IsZero() && !evt.Info.Timestamp.IsZero() && evt.Info.Timestamp.Before(linkedAt.Add(-2*time.Minute)) {
		return "", "", false, "older_than_link_time"
	}

	senderDigits := NormalizePhone(resolvedSenderPhoneDigits)
	if senderDigits == "" {
		// Fall back to direct JID fields if they carry a phone number.
		switch {
		case evt.Info.Sender.Server == types.DefaultUserServer || evt.Info.Sender.Server == types.LegacyUserServer:
			senderDigits = NormalizePhone(evt.Info.Sender.User)
		case evt.Info.SenderAlt.Server == types.DefaultUserServer || evt.Info.SenderAlt.Server == types.LegacyUserServer:
			senderDigits = NormalizePhone(evt.Info.SenderAlt.User)
		case evt.Info.Chat.Server == types.DefaultUserServer || evt.Info.Chat.Server == types.LegacyUserServer:
			senderDigits = NormalizePhone(evt.Info.Chat.User)
		}
	}

	normOwn := NormalizePhone(ownPhoneDigits)
	normTarget := NormalizePhone(targetPhoneDigits)

	if normTarget != "" && senderDigits != "" && senderDigits == normTarget {
		return "", "", false, "from_target_loop_prevention"
	}
	if normOwn != "" && senderDigits != "" && senderDigits == normOwn {
		return "", "", false, "from_self"
	}

	extracted, isText := ExtractPlainText(evt.Message)
	if !isText {
		return "", "", false, "non_text_or_empty"
	}

	senderLabel = BuildSenderLabel(evt.Info.PushName, senderDigits, evt.Info.Sender.User)
	return extracted, senderLabel, true, ""
}

// BuildSenderLabel constructs a clean human-readable sender identifier.
func BuildSenderLabel(pushName, phoneDigits, fallbackUser string) string {
	name := strings.TrimSpace(pushName)
	phone := FormatDisplayPhone(NormalizePhone(phoneDigits))

	switch {
	case name != "" && phone != "":
		if strings.EqualFold(name, phone) || NormalizePhone(name) == NormalizePhone(phoneDigits) {
			return phone
		}
		return fmt.Sprintf("%s (%s)", name, phone)
	case phone != "":
		return phone
	case name != "":
		return name
	case strings.TrimSpace(fallbackUser) != "":
		return strings.TrimSpace(fallbackUser)
	default:
		return "Unknown"
	}
}

// FormatSMSMessage formats an SMS for delivery to WhatsApp.
func FormatSMSMessage(sender, body string) string {
	cleanSender := strings.TrimSpace(sender)
	if cleanSender == "" {
		cleanSender = "Unknown"
	}
	cleanBody := strings.TrimSpace(body)
	return fmt.Sprintf("📩 SMS from %s\n%s", cleanSender, cleanBody)
}

// FormatWhatsAppMessage formats an incoming WhatsApp DM for delivery to the target WhatsApp number.
func FormatWhatsAppMessage(senderLabel, body string) string {
	cleanSender := strings.TrimSpace(senderLabel)
	if cleanSender == "" {
		cleanSender = "Unknown"
	}
	cleanBody := strings.TrimSpace(body)
	return fmt.Sprintf("💬 WhatsApp from %s\n%s", cleanSender, cleanBody)
}

// TruncatePreview creates a single-line preview safe for UI logs.
func TruncatePreview(text string, maxRunes int) string {
	single := strings.Join(strings.Fields(text), " ")
	if maxRunes <= 0 || utf8.RuneCountInString(single) <= maxRunes {
		return single
	}
	runes := []rune(single)
	if maxRunes <= 1 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-1]) + "…"
}
