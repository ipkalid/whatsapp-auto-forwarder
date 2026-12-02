package main

/*
#include <stdlib.h>
*/
import "C"
import (
	"encoding/json"
	"sync"
	"time"
	"unsafe"

	"github.com/workhub/engine/internal/bridge"
)

var (
	engineOnce sync.Once
	globalEng  *bridge.Engine
)

func getEngine() *bridge.Engine {
	engineOnce.Do(func() {
		globalEng = bridge.NewEngine()
	})
	return globalEng
}

func marshalAction(resp bridge.ActionResponse) *C.char {
	b, err := json.Marshal(resp)
	if err != nil {
		return C.CString(`{"ok":false,"error":"json marshal error"}`)
	}
	return C.CString(string(b))
}

func cBytesToString(ptr *C.char, length C.int) string {
	if ptr == nil || length <= 0 {
		return ""
	}
	return C.GoStringN(ptr, length)
}

//export GoStartEngine
func GoStartEngine(dataDirPtr *C.char, dataDirLen C.int, cfgPtr *C.char, cfgLen C.int) *C.char {
	dataDir := cBytesToString(dataDirPtr, dataDirLen)
	cfgJSON := cBytesToString(cfgPtr, cfgLen)

	var cfg bridge.Config
	if cfgJSON != "" {
		if err := json.Unmarshal([]byte(cfgJSON), &cfg); err != nil {
			return marshalAction(bridge.ActionResponse{OK: false, Error: "invalid config json: " + err.Error()})
		}
	}

	if err := getEngine().Start(dataDir, cfg); err != nil {
		return marshalAction(bridge.ActionResponse{OK: false, Error: err.Error()})
	}
	return marshalAction(bridge.ActionResponse{OK: true})
}

//export GoStopEngine
func GoStopEngine() {
	getEngine().Stop()
}

//export GoUpdateConfig
func GoUpdateConfig(cfgPtr *C.char, cfgLen C.int) *C.char {
	cfgJSON := cBytesToString(cfgPtr, cfgLen)
	var cfg bridge.Config
	if err := json.Unmarshal([]byte(cfgJSON), &cfg); err != nil {
		return marshalAction(bridge.ActionResponse{OK: false, Error: "invalid config json: " + err.Error()})
	}
	if err := getEngine().UpdateConfig(cfg); err != nil {
		return marshalAction(bridge.ActionResponse{OK: false, Error: err.Error()})
	}
	return marshalAction(bridge.ActionResponse{OK: true})
}

//export GoRequestPairingCode
func GoRequestPairingCode(phonePtr *C.char, phoneLen C.int) *C.char {
	phone := cBytesToString(phonePtr, phoneLen)
	code, err := getEngine().RequestPairingCode(phone)
	if err != nil {
		return marshalAction(bridge.ActionResponse{OK: false, Error: err.Error()})
	}
	return marshalAction(bridge.ActionResponse{OK: true, PairingCode: code})
}

//export GoLogout
func GoLogout() *C.char {
	if err := getEngine().Logout(); err != nil {
		return marshalAction(bridge.ActionResponse{OK: false, Error: err.Error()})
	}
	return marshalAction(bridge.ActionResponse{OK: true})
}

//export GoEnqueueSMS
func GoEnqueueSMS(senderPtr *C.char, senderLen C.int, bodyPtr *C.char, bodyLen C.int, timestampMs C.longlong) *C.char {
	sender := cBytesToString(senderPtr, senderLen)
	body := cBytesToString(bodyPtr, bodyLen)
	inserted, err := getEngine().EnqueueSMS(sender, body, int64(timestampMs))
	if err != nil {
		return marshalAction(bridge.ActionResponse{OK: false, Error: err.Error()})
	}
	msg := "skipped"
	if inserted {
		msg = "queued"
	}
	return marshalAction(bridge.ActionResponse{OK: true, Message: msg})
}

//export GoSendTestMessage
func GoSendTestMessage() *C.char {
	if err := getEngine().SendTestMessage(); err != nil {
		return marshalAction(bridge.ActionResponse{OK: false, Error: err.Error()})
	}
	return marshalAction(bridge.ActionResponse{OK: true, Message: "Test message queued"})
}

//export GoReconnect
func GoReconnect() {
	getEngine().Reconnect()
}

//export GoRetryFailed
func GoRetryFailed() *C.char {
	count, err := getEngine().RetryFailed()
	if err != nil {
		return marshalAction(bridge.ActionResponse{OK: false, Error: err.Error()})
	}
	if count == 0 {
		return marshalAction(bridge.ActionResponse{OK: true, Message: "No failed messages to retry"})
	}
	return marshalAction(bridge.ActionResponse{OK: true, Message: "Retrying failed messages"})
}

//export GoGetStateJSON
func GoGetStateJSON() *C.char {
	return C.CString(getEngine().StateJSON())
}

//export GoWaitNextEventJSON
func GoWaitNextEventJSON(timeoutMs C.longlong) *C.char {
	timeout := time.Duration(timeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return C.CString(getEngine().WaitNextEventJSON(timeout))
}

//export GoFreeCString
func GoFreeCString(ptr *C.char) {
	if ptr != nil {
		C.free(unsafe.Pointer(ptr))
	}
}

func main() {}
