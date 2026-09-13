package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGPSHandlerReceivesESPDataAndLatestReturnsIt(t *testing.T) {
	gpsHub = NewGPSHub()

	req := httptest.NewRequest(
		http.MethodGet,
		"/gps?device=esp32s3&gps_valid=true&lat=30.432466&lon=103.980935&sat=9&speed=6.39&altitude=415.7&hdop=1.26",
		nil,
	)
	rec := httptest.NewRecorder()

	gpsHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("gpsHandler status = %d, want %d. body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var gpsResp Response
	if err := json.NewDecoder(rec.Body).Decode(&gpsResp); err != nil {
		t.Fatalf("decode gps response failed: %v", err)
	}

	if gpsResp.Status != "ok" {
		t.Fatalf("gps response status = %q, want ok", gpsResp.Status)
	}

	assertReceivedGPS(t, gpsResp.Received)

	latestReq := httptest.NewRequest(http.MethodGet, "/latest", nil)
	latestRec := httptest.NewRecorder()

	latestHandler(latestRec, latestReq)

	if latestRec.Code != http.StatusOK {
		t.Fatalf("latestHandler status = %d, want %d. body=%s", latestRec.Code, http.StatusOK, latestRec.Body.String())
	}

	var latestResp Response
	if err := json.NewDecoder(latestRec.Body).Decode(&latestResp); err != nil {
		t.Fatalf("decode latest response failed: %v", err)
	}

	assertReceivedGPS(t, latestResp.Received)
}

func TestGPSHandlerMarksInvalidCoordinatesAsInvalid(t *testing.T) {
	gpsHub = NewGPSHub()

	req := httptest.NewRequest(
		http.MethodGet,
		"/gps?device=esp32s3&gps_valid=true&lat=130.432466&lon=103.980935",
		nil,
	)
	rec := httptest.NewRecorder()

	gpsHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("gpsHandler status = %d, want %d. body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var resp Response
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response failed: %v", err)
	}

	if resp.Received.Valid {
		t.Fatal("received.Valid = true, want false for latitude outside [-90, 90]")
	}

	if resp.Received.Source != "unknown" {
		t.Fatalf("received.Source = %q, want unknown", resp.Received.Source)
	}
}

func TestLatestHandlerReturnsNotFoundBeforeAnyGPSData(t *testing.T) {
	gpsHub = NewGPSHub()

	req := httptest.NewRequest(http.MethodGet, "/latest", nil)
	rec := httptest.NewRecorder()

	latestHandler(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("latestHandler status = %d, want %d. body=%s", rec.Code, http.StatusNotFound, rec.Body.String())
	}
}

func TestHealthHandlerReturnsOK(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	healthHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("healthHandler status = %d, want %d. body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}

	if got := rec.Header().Get("Content-Type"); got != "text/plain" {
		t.Fatalf("Content-Type = %q, want text/plain", got)
	}

	if got := rec.Body.String(); got != "OK" {
		t.Fatalf("body = %q, want OK", got)
	}
}

func TestWSHandlerUpgradesAndSendsLatestGPSData(t *testing.T) {
	gpsHub = NewGPSHub()
	go gpsHub.Run()

	lat := 30.432466
	lon := 103.980935
	sat := 9
	speed := 6.39
	altitude := 415.7
	hdop := 1.26

	gpsHub.StoreLatest(GPSData{
		TimeUTC:  "2026-09-13T04:15:55Z",
		ClientIP: "127.0.0.1:12345",
		Path:     "/gps",
		Device:   "esp32s3",
		GPSValid: true,
		Lat:      &lat,
		Lon:      &lon,
		Sat:      &sat,
		Speed:    &speed,
		Altitude: &altitude,
		HDOP:     &hdop,
		Valid:    true,
		Source:   "gnss",
	})

	server := httptest.NewServer(http.HandlerFunc(wsHandler))
	defer server.Close()

	conn, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatalf("dial test server failed: %v", err)
	}
	defer conn.Close()

	reader := bufio.NewReader(conn)
	key := "dGhlIHNhbXBsZSBub25jZQ=="
	request := strings.Join([]string{
		"GET /ws HTTP/1.1",
		fmt.Sprintf("Host: %s", server.Listener.Addr().String()),
		"Upgrade: websocket",
		"Connection: Upgrade",
		"Sec-WebSocket-Version: 13",
		fmt.Sprintf("Sec-WebSocket-Key: %s", key),
		"",
		"",
	}, "\r\n")

	if _, err := conn.Write([]byte(request)); err != nil {
		t.Fatalf("write websocket handshake failed: %v", err)
	}

	resp, err := http.ReadResponse(reader, nil)
	if err != nil {
		t.Fatalf("read websocket handshake response failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("websocket status = %d, want %d", resp.StatusCode, http.StatusSwitchingProtocols)
	}

	if got := resp.Header.Get("Sec-WebSocket-Accept"); got != computeWebSocketAccept(key) {
		t.Fatalf("Sec-WebSocket-Accept = %q, want %q", got, computeWebSocketAccept(key))
	}

	opcode, payload := readServerFrame(t, conn, reader)
	if opcode != 0x1 {
		t.Fatalf("websocket opcode = %d, want text opcode 1", opcode)
	}

	var pushed GPSData
	if err := json.Unmarshal(payload, &pushed); err != nil {
		t.Fatalf("decode websocket payload failed: %v. payload=%s", err, string(payload))
	}

	assertReceivedGPS(t, pushed)
}

func assertReceivedGPS(t *testing.T, data GPSData) {
	t.Helper()

	if data.Device != "esp32s3" {
		t.Fatalf("Device = %q, want esp32s3", data.Device)
	}

	if !data.GPSValid {
		t.Fatal("GPSValid = false, want true")
	}

	if !data.Valid {
		t.Fatal("Valid = false, want true")
	}

	if data.Source != "gnss" {
		t.Fatalf("Source = %q, want gnss", data.Source)
	}

	if data.Lat == nil || *data.Lat != 30.432466 {
		t.Fatalf("Lat = %v, want 30.432466", data.Lat)
	}

	if data.Lon == nil || *data.Lon != 103.980935 {
		t.Fatalf("Lon = %v, want 103.980935", data.Lon)
	}

	if data.Sat == nil || *data.Sat != 9 {
		t.Fatalf("Sat = %v, want 9", data.Sat)
	}

	if data.Speed == nil || *data.Speed != 6.39 {
		t.Fatalf("Speed = %v, want 6.39", data.Speed)
	}

	if data.Altitude == nil || *data.Altitude != 415.7 {
		t.Fatalf("Altitude = %v, want 415.7", data.Altitude)
	}

	if data.HDOP == nil || *data.HDOP != 1.26 {
		t.Fatalf("HDOP = %v, want 1.26", data.HDOP)
	}
}

func readServerFrame(t *testing.T, conn net.Conn, reader *bufio.Reader) (byte, []byte) {
	t.Helper()

	if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("set read deadline failed: %v", err)
	}

	header := make([]byte, 2)
	if _, err := io.ReadFull(reader, header); err != nil {
		t.Fatalf("read websocket frame header failed: %v", err)
	}

	opcode := header[0] & 0x0F
	masked := header[1]&0x80 != 0
	if masked {
		t.Fatal("server websocket frame should not be masked")
	}

	length := uint64(header[1] & 0x7F)
	switch length {
	case 126:
		extended := make([]byte, 2)
		if _, err := io.ReadFull(reader, extended); err != nil {
			t.Fatalf("read extended websocket payload length failed: %v", err)
		}
		length = uint64(binary.BigEndian.Uint16(extended))
	case 127:
		extended := make([]byte, 8)
		if _, err := io.ReadFull(reader, extended); err != nil {
			t.Fatalf("read extended websocket payload length failed: %v", err)
		}
		length = binary.BigEndian.Uint64(extended)
	}

	payload := make([]byte, length)
	if _, err := io.ReadFull(reader, payload); err != nil {
		t.Fatalf("read websocket payload failed: %v", err)
	}

	return opcode, payload
}
