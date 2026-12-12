package platform

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/http2"
)

const vendorGrpcAddr = "127.0.0.1:3814"

var (
	vendorClientOnce sync.Once
	vendorClient     *http.Client
	vendorStartMu    sync.Mutex
	vendorStartedAt  time.Time
)

func vendorHTTPClient() *http.Client {
	vendorClientOnce.Do(func() {
		transport := &http2.Transport{
			AllowHTTP: true,
			DialTLSContext: func(ctx context.Context, network, addr string, _ *tls.Config) (net.Conn, error) {
				var dialer net.Dialer
				return dialer.DialContext(ctx, network, addr)
			},
		}
		vendorClient = &http.Client{Transport: transport}
	})
	return vendorClient
}

func vendorGrpcCall(method string, payload []byte, timeout time.Duration) ([]byte, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	frame := make([]byte, 5+len(payload))
	binary.BigEndian.PutUint32(frame[1:5], uint32(len(payload)))
	copy(frame[5:], payload)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+vendorGrpcAddr+"/driver.DriverGrpc/"+method, bytes.NewReader(frame))
	if err != nil {
		return nil, false
	}
	req.Header.Set("Content-Type", "application/grpc")
	req.Header.Set("TE", "trailers")

	resp, err := vendorHTTPClient().Do(req)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, false
	}

	header := make([]byte, 5)
	if _, err := io.ReadFull(resp.Body, header); err != nil {
		return nil, false
	}
	length := int(binary.BigEndian.Uint32(header[1:5]))
	if length < 0 || length > 1<<20 {
		return nil, false
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(resp.Body, body); err != nil {
		return nil, false
	}
	return body, true
}

func vendorDriverRunning() bool {
	conn, err := net.DialTimeout("tcp", vendorGrpcAddr, 300*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func ensureVendorDriver() bool {
	if vendorDriverRunning() {
		return true
	}
	vendorStartMu.Lock()
	defer vendorStartMu.Unlock()
	if vendorDriverRunning() {
		return true
	}
	if time.Since(vendorStartedAt) < 30*time.Second {
		return false
	}
	vendorStartedAt = time.Now()

	dir := os.Getenv("APPDATA")
	if dir == "" {
		return false
	}
	matches, err := filepath.Glob(filepath.Join(dir, "ROYALAXE Driver", "iot_driver_*.exe"))
	if err != nil || len(matches) == 0 {
		return false
	}
	if err := exec.Command(matches[len(matches)-1]).Start(); err != nil {
		return false
	}
	for i := 0; i < 20; i++ {
		time.Sleep(150 * time.Millisecond)
		if vendorDriverRunning() {
			return true
		}
	}
	return false
}

type vendorField struct {
	num    int
	wire   int
	value  []byte
	number uint64
}

func vendorParse(b []byte) []vendorField {
	var fields []vendorField
	for len(b) > 0 {
		key, n := binary.Uvarint(b)
		if n <= 0 {
			return fields
		}
		b = b[n:]
		f := vendorField{num: int(key >> 3), wire: int(key & 7)}
		switch f.wire {
		case 0:
			v, m := binary.Uvarint(b)
			if m <= 0 {
				return fields
			}
			f.number = v
			b = b[m:]
		case 1:
			if len(b) < 8 {
				return fields
			}
			f.value = b[:8]
			b = b[8:]
		case 2:
			length, m := binary.Uvarint(b)
			if m <= 0 || uint64(len(b)-m) < length {
				return fields
			}
			f.value = b[m : m+int(length)]
			b = b[m+int(length):]
		case 5:
			if len(b) < 4 {
				return fields
			}
			f.value = b[:4]
			b = b[4:]
		default:
			return fields
		}
		fields = append(fields, f)
	}
	return fields
}

func vendorFieldValue(fields []vendorField, num int) []byte {
	for _, f := range fields {
		if f.num == num && f.wire == 2 {
			return f.value
		}
	}
	return nil
}

func vendorDevicePaths() []string {
	body, ok := vendorGrpcCall("watchDevList", []byte{}, 2*time.Second)
	if !ok {
		return nil
	}
	var paths []string
	for _, devList := range vendorParse(body) {
		if devList.num != 1 || devList.wire != 2 {
			continue
		}
		for _, dj := range vendorParse(devList.value) {
			if dj.num != 1 || dj.wire != 2 {
				continue
			}
			device := vendorParse(dj.value)
			path := vendorFieldValue(device, 3)
			if len(path) == 0 {
				continue
			}
			paths = append(paths, string(path))
		}
	}
	return paths
}

func vendorBatteryLevel(vendorID, productID uint16) int {
	if !ensureVendorDriver() {
		return -1
	}
	paths := vendorDevicePaths()
	if len(paths) == 0 {
		return -1
	}

	var keyboardPath string
	for _, path := range paths {
		upper := strings.ToUpper(path)
		if !strings.Contains(upper, "MI_00") || !strings.HasSuffix(upper, `\KBD`) {
			continue
		}
		if !strings.Contains(upper, "VID_"+strings.ToUpper(vendorHex(vendorID))) ||
			!strings.Contains(upper, "PID_"+strings.ToUpper(vendorHex(productID))) {
			continue
		}
		keyboardPath = path
		break
	}
	if keyboardPath == "" {
		return -1
	}

	var send bytes.Buffer
	send.WriteByte(0x0A)
	send.WriteByte(byte(len(keyboardPath)))
	send.WriteString(keyboardPath)
	send.WriteByte(0x12)
	send.WriteByte(64)
	request := make([]byte, 64)
	request[0] = 0x83
	send.Write(request)
	send.WriteByte(0x18)
	send.WriteByte(0)
	send.WriteByte(0x20)
	send.WriteByte(0)
	if _, ok := vendorGrpcCall("sendMsg", send.Bytes(), 2*time.Second); !ok {
		return -1
	}

	var read bytes.Buffer
	read.WriteByte(0x0A)
	read.WriteByte(byte(len(keyboardPath)))
	read.WriteString(keyboardPath)
	response, ok := vendorGrpcCall("readMsg", read.Bytes(), 2*time.Second)
	if !ok {
		return -1
	}
	for _, f := range vendorParse(response) {
		if f.num != 2 || f.wire != 2 || len(f.value) < 2 {
			continue
		}
		if f.value[0] != 0x83 || f.value[1] > 100 {
			continue
		}
		return int(f.value[1])
	}
	return -1
}

func vendorHex(value uint16) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{
		digits[(value>>12)&0xF],
		digits[(value>>8)&0xF],
		digits[(value>>4)&0xF],
		digits[value&0xF],
	})
}
