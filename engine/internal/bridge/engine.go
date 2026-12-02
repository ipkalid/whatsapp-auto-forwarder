package bridge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

const (
	StatusStopped      = "stopped"
	StatusUnpaired     = "unpaired"
	StatusPairing      = "pairing"
	StatusConnecting   = "connecting"
	StatusConnected    = "connected"
	StatusDisconnected = "disconnected"
	StatusLoggedOut    = "logged_out"
	StatusError        = "error"

	metaKeyLinkedAtMs  = "linked_at_ms"
	maxDeliveryRetries = 12
)

// Engine owns the embedded WhatsApp Linked Device client, durable SQLite outbox, and delivery worker.
type Engine struct {
	mu        sync.RWMutex
	pairingMu sync.Mutex

	running bool
	dataDir string
	cfg     Config

	status           string
	statusDetail     string
	pairingCode      string
	pairingExpiresAt int64
	linkedAt         time.Time

	cachedTargetPhone string
	cachedTargetJID   types.JID

	store     *Store
	container *sqlstore.Container
	client    *whatsmeow.Client
	waLogger  waLog.Logger

	qrReadyCh    chan struct{}
	wakeWorkerCh chan struct{}
	stateCh      chan struct{}
	stopCh       chan struct{}
	workerDone   chan struct{}

	// Optional test hooks for deterministic unit tests.
	nowFn  func() time.Time
	sendFn func(ctx context.Context, targetPhoneDigits string, text string) error
}

// NewEngine creates a stopped Engine ready to Start.
func NewEngine() *Engine {
	return &Engine{
		status:       StatusStopped,
		statusDetail: "Service stopped",
		wakeWorkerCh: make(chan struct{}, 1),
		stateCh:      make(chan struct{}, 1),
		nowFn:        time.Now,
	}
}

func (e *Engine) now() time.Time {
	if e.nowFn != nil {
		return e.nowFn()
	}
	return time.Now()
}

// Start initializes storage and WhatsApp client inside dataDir.
func (e *Engine) Start(dataDir string, cfg Config) error {
	e.mu.Lock()
	if e.running {
		e.cfg = sanitizeConfig(cfg)
		e.mu.Unlock()
		e.notifyStateChanged()
		e.wakeWorker()
		return nil
	}
	e.mu.Unlock()

	if strings.TrimSpace(dataDir) == "" {
		return errors.New("dataDir is required")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return fmt.Errorf("create dataDir: %w", err)
	}

	bridgeStore, err := OpenStore(filepath.Join(dataDir, "workhub_bridge.db"))
	if err != nil {
		return err
	}

	// Set a clean companion device label shown inside WhatsApp -> Linked Devices.
	store.SetOSInfo("WA Auto Forwarder", [3]uint32{1, 0, 0})

	waDBPath := filepath.Join(dataDir, "whatsmeow.db")
	waDSN := fmt.Sprintf("file:%s?_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000", waDBPath)
	logger := waLog.Noop

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	container, err := sqlstore.New(ctx, "sqlite3", waDSN, logger)
	if err != nil {
		_ = bridgeStore.Close()
		return fmt.Errorf("open whatsmeow store: %w", err)
	}

	deviceStore, err := container.GetFirstDevice(ctx)
	if err != nil {
		_ = container.Close()
		_ = bridgeStore.Close()
		return fmt.Errorf("load whatsapp device: %w", err)
	}

	client := e.newClient(deviceStore, logger)

	linkedAt := loadLinkedAt(bridgeStore)
	if deviceStore.ID != nil && linkedAt.IsZero() {
		linkedAt = e.now()
		_ = bridgeStore.SetMeta(metaKeyLinkedAtMs, strconv.FormatInt(linkedAt.UnixMilli(), 10))
	}

	stopCh := make(chan struct{})
	workerDone := make(chan struct{})

	e.mu.Lock()
	e.running = true
	e.dataDir = dataDir
	e.cfg = sanitizeConfig(cfg)
	e.store = bridgeStore
	e.container = container
	e.client = client
	e.waLogger = logger
	e.linkedAt = linkedAt
	e.pairingCode = ""
	e.pairingExpiresAt = 0
	e.cachedTargetPhone = ""
	e.cachedTargetJID = types.EmptyJID
	e.stopCh = stopCh
	e.workerDone = workerDone

	shouldAutoConnect := deviceStore.ID != nil
	if shouldAutoConnect {
		e.status = StatusConnecting
		e.statusDetail = "Connecting to WhatsApp..."
	} else {
		e.status = StatusUnpaired
		e.statusDetail = "Not linked — enter this phone's number to get a pairing code"
	}
	e.mu.Unlock()

	go e.deliveryLoop(stopCh, workerDone)

	if shouldAutoConnect {
		go e.connectExisting(client, stopCh)
	}

	e.notifyStateChanged()
	return nil
}

func (e *Engine) newClient(deviceStore *store.Device, logger waLog.Logger) *whatsmeow.Client {
	cli := whatsmeow.NewClient(deviceStore, logger)
	cli.EnableAutoReconnect = true
	cli.InitialAutoReconnect = true
	cli.AutoTrustIdentity = true
	cli.AddEventHandler(e.handleEvent)
	return cli
}

func (e *Engine) connectExisting(cli *whatsmeow.Client, stopCh <-chan struct{}) {
	select {
	case <-stopCh:
		return
	default:
	}

	if err := cli.Connect(); err != nil {
		e.mu.Lock()
		if e.client == cli && e.running {
			e.status = StatusDisconnected
			e.statusDetail = "Connection failed, retrying: " + err.Error()
		}
		e.mu.Unlock()
		e.notifyStateChanged()
	}
}

// Stop shuts down the WhatsApp connection, delivery worker, and SQLite stores cleanly.
func (e *Engine) Stop() {
	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		return
	}
	e.running = false
	stopCh := e.stopCh
	workerDone := e.workerDone
	cli := e.client
	container := e.container
	st := e.store

	e.client = nil
	e.container = nil
	e.store = nil
	e.pairingCode = ""
	e.pairingExpiresAt = 0
	e.status = StatusStopped
	e.statusDetail = "Service stopped"
	e.mu.Unlock()

	if stopCh != nil {
		close(stopCh)
	}
	if workerDone != nil {
		<-workerDone
	}
	if cli != nil {
		cli.Disconnect()
	}
	if container != nil {
		_ = container.Close()
	}
	if st != nil {
		_ = st.Close()
	}

	e.notifyStateChanged()
}

// UpdateConfig applies new forwarding configuration immediately.
func (e *Engine) UpdateConfig(cfg Config) error {
	clean := sanitizeConfig(cfg)
	var targetChanged bool
	var st *Store

	e.mu.Lock()
	targetChanged = e.cfg.TargetPhone != clean.TargetPhone
	e.cfg = clean
	if targetChanged {
		e.cachedTargetPhone = ""
		e.cachedTargetJID = types.EmptyJID
	}
	st = e.store
	e.mu.Unlock()

	if targetChanged && st != nil && ValidatePhoneDigits(clean.TargetPhone) {
		_, _ = st.RetryFailed(e.now().UnixMilli())
	}

	e.notifyStateChanged()
	e.wakeWorker()
	return nil
}

// RequestPairingCode connects an unpaired WhatsApp client and returns an 8-character pairing code.
func (e *Engine) RequestPairingCode(sourcePhone string) (string, error) {
	digits := NormalizePhone(sourcePhone)
	if !ValidatePhoneDigits(digits) {
		return "", errors.New("enter this phone's WhatsApp number with country code (e.g. +15551234567)")
	}

	e.pairingMu.Lock()
	defer e.pairingMu.Unlock()

	e.mu.Lock()
	if !e.running || e.client == nil {
		e.mu.Unlock()
		return "", errors.New("background service is not running")
	}
	cli := e.client
	stopCh := e.stopCh
	if cli.Store != nil && cli.Store.ID != nil {
		e.mu.Unlock()
		return "", errors.New("WhatsApp is already linked — unlink first to pair another account")
	}

	qrReadyCh := make(chan struct{}, 1)
	e.qrReadyCh = qrReadyCh
	e.pairingCode = ""
	e.pairingExpiresAt = 0
	e.status = StatusConnecting
	e.statusDetail = "Opening WhatsApp pairing session..."
	e.mu.Unlock()
	e.notifyStateChanged()

	// Start from a clean login websocket so we receive the full ~160-second pairing window.
	if cli.IsConnected() {
		cli.Disconnect()
	}

	if err := cli.Connect(); err != nil {
		e.setStatus(StatusError, "Failed to connect to WhatsApp: "+err.Error())
		return "", fmt.Errorf("connect whatsapp: %w", err)
	}

	// Wait for the initial QR event which signals the login websocket handshake is ready.
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()

	select {
	case <-qrReadyCh:
	case <-stopCh:
		return "", errors.New("service stopped while starting pairing")
	case <-timer.C:
		cli.Disconnect()
		e.setStatus(StatusUnpaired, "Timed out waiting for WhatsApp login handshake — check internet and retry")
		return "", errors.New("timed out waiting for WhatsApp server handshake")
	}

	pairCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	rawCode, err := cli.PairPhone(pairCtx, digits, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
	if err != nil {
		cli.Disconnect()
		e.setStatus(StatusError, "Pairing code request failed: "+err.Error())
		return "", fmt.Errorf("request pairing code: %w", err)
	}

	formatted := FormatPairingCode(rawCode)
	expiresAt := e.now().Add(150 * time.Second).UnixMilli()

	e.mu.Lock()
	if e.running && e.client == cli {
		e.status = StatusPairing
		e.statusDetail = "Enter this code in WhatsApp → Linked devices → Link with phone number"
		e.pairingCode = formatted
		e.pairingExpiresAt = expiresAt
	}
	e.mu.Unlock()
	e.notifyStateChanged()
	return formatted, nil
}

// Logout unlinks the paired WhatsApp Linked Device and resets the session cleanly.
func (e *Engine) Logout() error {
	e.mu.RLock()
	if !e.running {
		e.mu.RUnlock()
		return errors.New("service is not running")
	}
	cli := e.client
	container := e.container
	st := e.store
	logger := e.waLogger
	e.mu.RUnlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if cli != nil {
		if cli.Store != nil && cli.Store.ID != nil {
			if err := cli.Logout(ctx); err != nil {
				// Force local unlinking even if offline or server rejects logout.
				cli.Disconnect()
				_ = cli.Store.Delete(ctx)
			}
		} else {
			cli.Disconnect()
		}
	}

	if st != nil {
		_ = st.DeleteMeta(metaKeyLinkedAtMs)
	}

	var freshClient *whatsmeow.Client
	if container != nil {
		deviceStore, err := container.GetFirstDevice(ctx)
		if err != nil {
			return fmt.Errorf("recreate device store: %w", err)
		}
		freshClient = e.newClient(deviceStore, logger)
	}

	e.mu.Lock()
	if e.running {
		e.client = freshClient
		e.linkedAt = time.Time{}
		e.pairingCode = ""
		e.pairingExpiresAt = 0
		e.cachedTargetPhone = ""
		e.cachedTargetJID = types.EmptyJID
		e.status = StatusUnpaired
		e.statusDetail = "WhatsApp unlinked"
	}
	e.mu.Unlock()

	e.notifyStateChanged()
	return nil
}

// Reconnect nudges the WhatsApp websocket after mobile network switches (Wi-Fi <-> cellular).
func (e *Engine) Reconnect() {
	e.mu.RLock()
	if !e.running || e.client == nil || e.client.Store == nil || e.client.Store.ID == nil {
		e.mu.RUnlock()
		return
	}
	cli := e.client
	stopCh := e.stopCh
	e.mu.RUnlock()

	go func() {
		if cli.IsConnected() {
			cli.ResetConnection()
		} else {
			e.connectExisting(cli, stopCh)
		}
		e.wakeWorker()
	}()
}

// RetryFailed resets failed outbox messages back to pending and wakes the delivery worker.
func (e *Engine) RetryFailed() (int64, error) {
	e.mu.RLock()
	st := e.store
	e.mu.RUnlock()
	if st == nil {
		return 0, errors.New("service is not running")
	}
	count, err := st.RetryFailed(e.now().UnixMilli())
	if err != nil {
		return 0, err
	}
	if count > 0 {
		e.notifyStateChanged()
		e.wakeWorker()
	}
	return count, nil
}

// EnqueueSMS persists an incoming SMS to the durable outbox and schedules immediate WhatsApp delivery.
func (e *Engine) EnqueueSMS(sender, body string, timestampMs int64) (bool, error) {
	e.mu.RLock()
	st := e.store
	cfg := e.cfg
	e.mu.RUnlock()

	if st == nil {
		return false, errors.New("engine is not running")
	}
	if !cfg.ForwardSMS {
		return false, nil
	}
	if !ValidatePhoneDigits(cfg.TargetPhone) {
		return false, errors.New("target WhatsApp number is not configured")
	}
	cleanBody := strings.TrimSpace(body)
	if cleanBody == "" {
		return false, nil
	}
	cleanSender := strings.TrimSpace(sender)
	if cleanSender == "" {
		cleanSender = "Unknown"
	}

	if timestampMs <= 0 {
		timestampMs = e.now().UnixMilli()
	}

	// Bucket timestamp to 2-second granularity to suppress duplicate Android SMS broadcast deliveries.
	bucket := timestampMs / 2000
	hash := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%s", cleanSender, bucket, cleanBody)))
	dedupKey := "sms:" + hex.EncodeToString(hash[:16])

	formatted := FormatSMSMessage(cleanSender, cleanBody)
	preview := TruncatePreview(cleanBody, 120)

	_, inserted, err := st.EnqueueIfNew(dedupKey, SourceSMS, cleanSender, preview, formatted, e.now().UnixMilli())
	if err != nil {
		return false, err
	}
	if inserted {
		e.notifyStateChanged()
		e.wakeWorker()
	}
	return inserted, nil
}

// SendTestMessage queues a test WhatsApp message to verify target delivery end-to-end.
func (e *Engine) SendTestMessage() error {
	e.mu.RLock()
	st := e.store
	cfg := e.cfg
	cli := e.client
	e.mu.RUnlock()

	if st == nil {
		return errors.New("background service is not running")
	}
	if !ValidatePhoneDigits(cfg.TargetPhone) {
		return errors.New("set a valid destination WhatsApp number first")
	}
	if e.sendFn == nil && (cli == nil || cli.Store == nil || cli.Store.ID == nil) {
		return errors.New("link WhatsApp first before sending a test message")
	}

	formatted := fmt.Sprintf("✅ WhatsApp Auto Forwarder test (%s)\nLocal SMS and WhatsApp forwarding is active.", e.now().Format("15:04:05"))
	_, _, err := st.EnqueueIfNew("", SourceTest, "WA Auto Forwarder", "Test forwarding message", formatted, e.now().UnixMilli())
	if err != nil {
		return err
	}
	e.notifyStateChanged()
	e.wakeWorker()
	return nil
}

// StateSnapshot returns the current status, counters, and recent logs for UI rendering.
func (e *Engine) StateSnapshot() StateSnapshot {
	e.mu.RLock()
	snap := StateSnapshot{
		Status:           e.status,
		StatusDetail:     e.statusDetail,
		PairingCode:      e.pairingCode,
		PairingExpiresAt: e.pairingExpiresAt,
		TargetPhone:      FormatDisplayPhone(e.cfg.TargetPhone),
		ForwardSMS:       e.cfg.ForwardSMS,
		ForwardWhatsApp:  e.cfg.ForwardWhatsApp,
		RecentLogs:       []LogEntry{},
	}
	if e.client != nil && e.client.Store != nil && e.client.Store.ID != nil {
		jid := e.client.Store.ID.ToNonAD()
		snap.LinkedJID = jid.String()
		snap.LinkedPhone = FormatDisplayPhone(NormalizePhone(jid.User))
	}
	st := e.store
	e.mu.RUnlock()

	if snap.PairingCode != "" && snap.PairingExpiresAt > 0 && e.now().UnixMilli() > snap.PairingExpiresAt {
		snap.PairingCode = ""
		snap.PairingExpiresAt = 0
		if snap.Status == StatusPairing {
			snap.Status = StatusUnpaired
			snap.StatusDetail = "Pairing code expired — request a new one"
		}
	}

	if st != nil {
		pending, sentSMS, sentWA, failed, err := st.Stats()
		if err == nil {
			snap.PendingCount = pending
			snap.SentSMSCount = sentSMS
			snap.SentWACount = sentWA
			snap.FailedCount = failed
		}
		logs, err := st.RecentLogs(40)
		if err == nil && logs != nil {
			snap.RecentLogs = logs
		}
	}

	return snap
}

// StateJSON returns the serialized JSON of StateSnapshot.
func (e *Engine) StateJSON() string {
	b, err := json.Marshal(e.StateSnapshot())
	if err != nil {
		return `{"status":"error","statusDetail":"failed to marshal state"}`
	}
	return string(b)
}

// WaitNextEventJSON blocks until engine state changes or timeout expires.
func (e *Engine) WaitNextEventJSON(timeout time.Duration) string {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-e.stateCh:
		return e.StateJSON()
	case <-timer.C:
		return ""
	}
}

func (e *Engine) handleEvent(rawEvt any) {
	switch evt := rawEvt.(type) {
	case *events.QR:
		e.mu.Lock()
		if e.qrReadyCh != nil {
			select {
			case e.qrReadyCh <- struct{}{}:
			default:
			}
		}
		e.mu.Unlock()

	case *events.PairSuccess:
		now := e.now()
		e.mu.Lock()
		e.pairingCode = ""
		e.pairingExpiresAt = 0
		e.linkedAt = now
		e.status = StatusConnecting
		e.statusDetail = "Linked! Finishing connection..."
		st := e.store
		e.mu.Unlock()

		if st != nil {
			_ = st.SetMeta(metaKeyLinkedAtMs, strconv.FormatInt(now.UnixMilli(), 10))
		}
		e.notifyStateChanged()

	case *events.PairError:
		detail := "Pairing failed"
		if evt.Error != nil {
			detail = "Pairing failed: " + evt.Error.Error()
		}
		e.mu.Lock()
		e.pairingCode = ""
		e.pairingExpiresAt = 0
		e.status = StatusError
		e.statusDetail = detail
		e.mu.Unlock()
		e.notifyStateChanged()

	case *events.Connected:
		e.mu.Lock()
		e.pairingCode = ""
		e.pairingExpiresAt = 0
		e.status = StatusConnected
		e.statusDetail = "Connected and forwarding in background"
		e.mu.Unlock()
		e.notifyStateChanged()
		e.wakeWorker()

	case *events.Disconnected:
		e.mu.Lock()
		if e.running {
			if e.client != nil && e.client.Store != nil && e.client.Store.ID != nil {
				e.status = StatusDisconnected
				e.statusDetail = "Disconnected — reconnecting automatically..."
			} else if e.status != StatusPairing {
				e.status = StatusUnpaired
				e.statusDetail = "Not linked"
			}
		}
		e.mu.Unlock()
		e.notifyStateChanged()

	case *events.StreamReplaced:
		e.setStatus(StatusDisconnected, "Connection replaced by another session")

	case *events.LoggedOut:
		e.handleRemoteLoggedOut(evt)

	case *events.Message:
		e.handleIncomingWhatsApp(evt)
	}
}

func (e *Engine) handleRemoteLoggedOut(evt *events.LoggedOut) {
	e.mu.RLock()
	cli := e.client
	container := e.container
	st := e.store
	logger := e.waLogger
	e.mu.RUnlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if cli != nil {
		cli.Disconnect()
		if cli.Store != nil {
			_ = cli.Store.Delete(ctx)
		}
	}
	if st != nil {
		_ = st.DeleteMeta(metaKeyLinkedAtMs)
	}

	var freshClient *whatsmeow.Client
	if container != nil {
		if deviceStore, err := container.GetFirstDevice(ctx); err == nil {
			freshClient = e.newClient(deviceStore, logger)
		}
	}

	detail := "Unlinked from WhatsApp on phone — pair again to resume"
	if evt != nil && evt.PermanentDisconnectDescription() != "" {
		detail = "Logged out: " + evt.PermanentDisconnectDescription()
	}

	e.mu.Lock()
	if e.running {
		e.client = freshClient
		e.linkedAt = time.Time{}
		e.pairingCode = ""
		e.pairingExpiresAt = 0
		e.cachedTargetPhone = ""
		e.cachedTargetJID = types.EmptyJID
		e.status = StatusLoggedOut
		e.statusDetail = detail
	}
	e.mu.Unlock()
	e.notifyStateChanged()
}

func (e *Engine) handleIncomingWhatsApp(evt *events.Message) {
	e.mu.RLock()
	if !e.running {
		e.mu.RUnlock()
		return
	}
	cfg := e.cfg
	st := e.store
	cli := e.client
	linkedAt := e.linkedAt
	var ownPhone string
	if cli != nil && cli.Store != nil && cli.Store.ID != nil {
		ownPhone = NormalizePhone(cli.Store.ID.User)
	}
	e.mu.RUnlock()

	if !cfg.ForwardWhatsApp || !ValidatePhoneDigits(cfg.TargetPhone) || st == nil {
		return
	}

	resolvedSenderPhone := e.resolveSenderPhone(cli, evt)
	text, senderLabel, ok, _ := ShouldForwardWhatsApp(evt, ownPhone, cfg.TargetPhone, resolvedSenderPhone, linkedAt)
	if !ok {
		return
	}

	dedupKey := ""
	if evt.Info.ID != "" {
		dedupKey = "wa:" + string(evt.Info.ID)
	}
	formatted := FormatWhatsAppMessage(senderLabel, text)
	preview := TruncatePreview(text, 120)

	_, inserted, err := st.EnqueueIfNew(dedupKey, SourceWhatsApp, senderLabel, preview, formatted, e.now().UnixMilli())
	if err == nil && inserted {
		e.notifyStateChanged()
		e.wakeWorker()
	}
}

func (e *Engine) resolveSenderPhone(cli *whatsmeow.Client, evt *events.Message) string {
	if evt == nil {
		return ""
	}
	candidates := []types.JID{evt.Info.Sender, evt.Info.SenderAlt, evt.Info.Chat}
	for _, jid := range candidates {
		if jid.Server == types.DefaultUserServer || jid.Server == types.LegacyUserServer {
			if digits := NormalizePhone(jid.User); digits != "" {
				return digits
			}
		}
	}
	// Resolve WhatsApp LIDs to phone numbers using whatsmeow's local LID store when available.
	if cli != nil && cli.Store != nil && cli.Store.LIDs != nil {
		for _, jid := range []types.JID{evt.Info.Sender, evt.Info.Chat} {
			if jid.Server == types.HiddenUserServer && !jid.IsEmpty() {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				pn, err := cli.Store.LIDs.GetPNForLID(ctx, jid.ToNonAD())
				cancel()
				if err == nil && !pn.IsEmpty() {
					if digits := NormalizePhone(pn.User); digits != "" {
						return digits
					}
				}
			}
		}
	}
	return ""
}

func (e *Engine) deliveryLoop(stopCh <-chan struct{}, doneCh chan<- struct{}) {
	defer close(doneCh)

	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()

	for {
		waitDur := e.processOutboxOnce()
		if waitDur <= 0 || waitDur > 30*time.Second {
			waitDur = 30 * time.Second
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(waitDur)

		select {
		case <-stopCh:
			return
		case <-e.wakeWorkerCh:
		case <-timer.C:
		}
	}
}

func (e *Engine) processOutboxOnce() time.Duration {
	for {
		e.mu.RLock()
		if !e.running {
			e.mu.RUnlock()
			return 30 * time.Second
		}
		st := e.store
		targetDigits := e.cfg.TargetPhone
		cli := e.client
		sendHook := e.sendFn
		e.mu.RUnlock()

		if st == nil || !ValidatePhoneDigits(targetDigits) {
			return 15 * time.Second
		}
		if sendHook == nil && (cli == nil || !cli.IsConnected() || !cli.IsLoggedIn()) {
			return 5 * time.Second
		}

		nowMs := e.now().UnixMilli()
		item, nextDueMs, err := st.NextDue(nowMs)
		if err != nil {
			return 5 * time.Second
		}
		if item == nil {
			if nextDueMs > nowMs {
				return time.Duration(nextDueMs-nowMs) * time.Millisecond
			}
			return 30 * time.Second
		}

		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		sendErr := e.deliverText(ctx, targetDigits, item.FormattedBody)
		cancel()

		doneNowMs := e.now().UnixMilli()
		if sendErr != nil {
			_ = st.MarkAttemptFailed(item.ID, sendErr.Error(), doneNowMs, maxDeliveryRetries)
			e.notifyStateChanged()
			return 3 * time.Second
		}

		_ = st.MarkSent(item.ID, doneNowMs)
		e.notifyStateChanged()
	}
}

func (e *Engine) deliverText(ctx context.Context, targetDigits, text string) error {
	if e.sendFn != nil {
		return e.sendFn(ctx, targetDigits, text)
	}

	e.mu.RLock()
	cli := e.client
	cachedPhone := e.cachedTargetPhone
	cachedJID := e.cachedTargetJID
	e.mu.RUnlock()

	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		return errors.New("WhatsApp is not connected")
	}

	targetJID := cachedJID
	if cachedPhone != targetDigits || targetJID.IsEmpty() {
		resolved, err := e.resolveTargetJID(ctx, cli, targetDigits)
		if err != nil {
			return err
		}
		targetJID = resolved
		e.mu.Lock()
		e.cachedTargetPhone = targetDigits
		e.cachedTargetJID = targetJID
		e.mu.Unlock()
	}

	_, err := cli.SendMessage(ctx, targetJID, &waE2E.Message{
		Conversation: proto.String(text),
	})
	if err != nil {
		return fmt.Errorf("send WhatsApp message: %w", err)
	}
	return nil
}

func (e *Engine) resolveTargetJID(ctx context.Context, cli *whatsmeow.Client, targetDigits string) (types.JID, error) {
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	resp, err := cli.IsOnWhatsApp(checkCtx, []string{"+" + targetDigits})
	if err == nil && len(resp) > 0 {
		if !resp[0].IsIn {
			return types.EmptyJID, fmt.Errorf("number +%s is not registered on WhatsApp", targetDigits)
		}
		if !resp[0].JID.IsEmpty() {
			return resp[0].JID.ToNonAD(), nil
		}
	}
	// Fallback to standard phone-number JID if lookup failed due to transient rate limit.
	return types.NewJID(targetDigits, types.DefaultUserServer), nil
}

func (e *Engine) setStatus(status, detail string) {
	e.mu.Lock()
	e.status = status
	e.statusDetail = detail
	e.mu.Unlock()
	e.notifyStateChanged()
}

func (e *Engine) wakeWorker() {
	select {
	case e.wakeWorkerCh <- struct{}{}:
	default:
	}
}

func (e *Engine) notifyStateChanged() {
	select {
	case e.stateCh <- struct{}{}:
	default:
	}
}

func sanitizeConfig(cfg Config) Config {
	return Config{
		TargetPhone:     NormalizePhone(cfg.TargetPhone),
		ForwardSMS:      cfg.ForwardSMS,
		ForwardWhatsApp: cfg.ForwardWhatsApp,
	}
}

func loadLinkedAt(st *Store) time.Time {
	val, err := st.GetMeta(metaKeyLinkedAtMs)
	if err != nil || val == "" {
		return time.Time{}
	}
	ms, err := strconv.ParseInt(val, 10, 64)
	if err != nil || ms <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms)
}
