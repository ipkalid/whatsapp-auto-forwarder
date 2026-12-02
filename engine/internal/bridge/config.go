package bridge

import (
	"strings"
)

// Config holds the user-controlled forwarding settings.
type Config struct {
	TargetPhone     string `json:"targetPhone"`
	ForwardSMS      bool   `json:"forwardSms"`
	ForwardWhatsApp bool   `json:"forwardWhatsApp"`
}

// NormalizePhone strips formatting characters and returns pure international digits (no leading + or 00).
func NormalizePhone(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	hasPlus := strings.HasPrefix(trimmed, "+")

	var b strings.Builder
	b.Grow(len(trimmed))
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if c >= '0' && c <= '9' {
			b.WriteByte(c)
		}
	}
	digits := b.String()
	if !hasPlus && strings.HasPrefix(digits, "00") && len(digits) > 4 {
		digits = digits[2:]
	}
	return digits
}

// ValidatePhoneDigits checks if a normalized phone string is plausible for E.164 (7 to 15 digits).
func ValidatePhoneDigits(digits string) bool {
	return len(digits) >= 7 && len(digits) <= 15
}

// FormatDisplayPhone formats normalized digits with a leading '+'.
func FormatDisplayPhone(digits string) string {
	if digits == "" {
		return ""
	}
	return "+" + digits
}

// FormatPairingCode formats an 8-character WhatsApp pairing code as XXXX-XXXX.
func FormatPairingCode(code string) string {
	clean := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
	if len(clean) == 8 {
		return clean[:4] + "-" + clean[4:]
	}
	return clean
}

// LogEntry represents a recent forwarding event shown in the Android UI.
type LogEntry struct {
	ID          int64  `json:"id"`
	Source      string `json:"source"` // "sms", "whatsapp", "test"
	Sender      string `json:"sender"`
	Preview     string `json:"preview"`
	Status      string `json:"status"` // "pending", "sent", "failed"
	Attempts    int    `json:"attempts"`
	LastError   string `json:"lastError"`
	CreatedAtMs int64  `json:"createdAtMs"`
	UpdatedAtMs int64  `json:"updatedAtMs"`
}

// StateSnapshot is serialized to JSON and sent to the Android UI whenever engine state changes.
type StateSnapshot struct {
	Status           string     `json:"status"`
	StatusDetail     string     `json:"statusDetail"`
	LinkedPhone      string     `json:"linkedPhone"`
	LinkedJID        string     `json:"linkedJid"`
	PairingCode      string     `json:"pairingCode"`
	PairingExpiresAt int64      `json:"pairingExpiresAt"`
	TargetPhone      string     `json:"targetPhone"`
	ForwardSMS       bool       `json:"forwardSms"`
	ForwardWhatsApp  bool       `json:"forwardWhatsApp"`
	PendingCount     int        `json:"pendingCount"`
	SentSMSCount     int        `json:"sentSmsCount"`
	SentWACount      int        `json:"sentWaCount"`
	FailedCount      int        `json:"failedCount"`
	RecentLogs       []LogEntry `json:"recentLogs"`
}

// ActionResponse is returned from synchronous engine calls over JNI.
type ActionResponse struct {
	OK          bool   `json:"ok"`
	Error       string `json:"error,omitempty"`
	PairingCode string `json:"pairingCode,omitempty"`
	Message     string `json:"message,omitempty"`
}
