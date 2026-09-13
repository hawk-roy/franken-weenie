package main

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type GPSData struct {
	TimeUTC  string   `json:"time_utc"`
	ClientIP string   `json:"client_ip"`
	Path     string   `json:"path"`
	Device   string   `json:"device"`
	Msg      string   `json:"msg"`
	GPSValid bool     `json:"gps_valid"`
	Lat      *float64 `json:"lat"`
	Lon      *float64 `json:"lon"`
	Sat      *int     `json:"sat"`
	Speed    *float64 `json:"speed"`
	Altitude *float64 `json:"altitude"`
	HDOP     *float64 `json:"hdop"`
	Valid    bool     `json:"valid"`
	Source   string   `json:"source"`
}

type Response struct {
	Status   string  `json:"status"`
	Received GPSData `json:"received"`
}

type GPSHub struct {
	mu         sync.RWMutex
	latest     *GPSData
	clients    map[*WSClient]struct{}
	register   chan *WSClient
	unregister chan *WSClient
	broadcast  chan GPSData
}

type WSClient struct {
	conn net.Conn
	send chan []byte
	mu   sync.Mutex
}

var gpsHub = NewGPSHub()

func NewGPSHub() *GPSHub {
	return &GPSHub{
		clients:    make(map[*WSClient]struct{}),
		register:   make(chan *WSClient),
		unregister: make(chan *WSClient),
		broadcast:  make(chan GPSData, 16),
	}
}

func (h *GPSHub) Run() {
	for {
		select {
		case client := <-h.register:
			h.clients[client] = struct{}{}

			if latest := h.Latest(); latest != nil {
				payload, err := json.Marshal(latest)
				if err == nil {
					client.enqueue(payload)
				}
			}

			log.Printf("WebSocket client connected. clients=%d", len(h.clients))

		case client := <-h.unregister:
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				close(client.send)
				client.conn.Close()
				log.Printf("WebSocket client disconnected. clients=%d", len(h.clients))
			}

		case data := <-h.broadcast:
			payload, err := json.Marshal(data)
			if err != nil {
				log.Printf("marshal gps broadcast failed: %v", err)
				continue
			}

			for client := range h.clients {
				if !client.enqueue(payload) {
					delete(h.clients, client)
					close(client.send)
					client.conn.Close()
				}
			}

		}
	}
}

func (h *GPSHub) StoreLatest(data GPSData) {
	h.mu.Lock()
	h.latest = &data
	h.mu.Unlock()
}

func (h *GPSHub) Latest() *GPSData {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if h.latest == nil {
		return nil
	}

	data := *h.latest
	return &data
}

func (h *GPSHub) Broadcast(data GPSData) {
	select {
	case h.broadcast <- data:
	default:
		log.Println("GPS broadcast queue is full; dropping this update")
	}
}

func (c *WSClient) enqueue(payload []byte) bool {
	select {
	case c.send <- payload:
		return true
	default:
		return false
	}
}

func (c *WSClient) writeLoop(hub *GPSHub) {
	defer func() {
		hub.unregister <- c
	}()

	for payload := range c.send {
		if err := c.writeFrame(0x1, payload); err != nil {
			return
		}
	}
}

func (c *WSClient) readLoop(hub *GPSHub) {
	defer func() {
		hub.unregister <- c
	}()

	for {
		opcode, payload, err := readClientFrame(c.conn)
		if err != nil {
			return
		}

		switch opcode {
		case 0x8:
			c.writeFrame(0x8, nil)
			return
		case 0x9:
			if err := c.writeFrame(0xA, payload); err != nil {
				return
			}
		}
	}
}

func (c *WSClient) writeFrame(opcode byte, payload []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}

	header := []byte{0x80 | opcode}
	length := len(payload)

	switch {
	case length < 126:
		header = append(header, byte(length))
	case length <= 65535:
		header = append(header, 126, 0, 0)
		binary.BigEndian.PutUint16(header[len(header)-2:], uint16(length))
	default:
		header = append(header, 127, 0, 0, 0, 0, 0, 0, 0, 0)
		binary.BigEndian.PutUint64(header[len(header)-8:], uint64(length))
	}

	if _, err := c.conn.Write(header); err != nil {
		return err
	}

	_, err := c.conn.Write(payload)
	return err
}

func readClientFrame(conn net.Conn) (byte, []byte, error) {
	if err := conn.SetReadDeadline(time.Now().Add(70 * time.Second)); err != nil {
		return 0, nil, err
	}

	header := make([]byte, 2)
	if _, err := io.ReadFull(conn, header); err != nil {
		return 0, nil, err
	}

	opcode := header[0] & 0x0F
	masked := header[1]&0x80 != 0
	length := uint64(header[1] & 0x7F)

	switch length {
	case 126:
		extended := make([]byte, 2)
		if _, err := io.ReadFull(conn, extended); err != nil {
			return 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(extended))
	case 127:
		extended := make([]byte, 8)
		if _, err := io.ReadFull(conn, extended); err != nil {
			return 0, nil, err
		}
		length = binary.BigEndian.Uint64(extended)
	}

	if length > 1<<20 {
		return 0, nil, errors.New("websocket frame too large")
	}

	var mask []byte
	if masked {
		mask = make([]byte, 4)
		if _, err := io.ReadFull(conn, mask); err != nil {
			return 0, nil, err
		}
	}

	payload := make([]byte, length)
	if _, err := io.ReadFull(conn, payload); err != nil {
		return 0, nil, err
	}

	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}

	return opcode, payload, nil
}

func parseFloatParam(r *http.Request, key string) (*float64, bool) {
	value := r.URL.Query().Get(key)
	if value == "" {
		return nil, false
	}

	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return nil, false
	}

	return &parsed, true
}

func parseIntParam(r *http.Request, key string) (*int, bool) {
	value := r.URL.Query().Get(key)
	if value == "" {
		return nil, false
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return nil, false
	}

	return &parsed, true
}

func parseBoolParam(r *http.Request, key string) bool {
	value := r.URL.Query().Get(key)

	switch value {
	case "true", "1", "yes", "YES", "True":
		return true
	default:
		return false
	}
}

func gpsHandler(w http.ResponseWriter, r *http.Request) {
	setJSONHeaders(w)

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	device := r.URL.Query().Get("device")
	if device == "" {
		device = "unknown"
	}

	msg := r.URL.Query().Get("msg")
	gpsValid := parseBoolParam(r, "gps_valid")

	lat, hasLat := parseFloatParam(r, "lat")
	lon, hasLon := parseFloatParam(r, "lon")
	sat, _ := parseIntParam(r, "sat")
	speed, _ := parseFloatParam(r, "speed")
	altitude, _ := parseFloatParam(r, "altitude")
	hdop, _ := parseFloatParam(r, "hdop")

	valid := false
	source := "unknown"

	if gpsValid && hasLat && hasLon {
		if *lat >= -90 && *lat <= 90 && *lon >= -180 && *lon <= 180 {
			valid = true
			source = "gnss"
		}
	}

	data := GPSData{
		TimeUTC:  time.Now().UTC().Format(time.RFC3339Nano),
		ClientIP: r.RemoteAddr,
		Path:     r.URL.Path,
		Device:   device,
		Msg:      msg,
		GPSValid: gpsValid,
		Lat:      lat,
		Lon:      lon,
		Sat:      sat,
		Speed:    speed,
		Altitude: altitude,
		HDOP:     hdop,
		Valid:    valid,
		Source:   source,
	}

	log.Println("Received GPS Data")

	pretty, _ := json.MarshalIndent(data, "", "  ")
	log.Println(string(pretty))

	gpsHub.StoreLatest(data)
	gpsHub.Broadcast(data)

	resp := Response{
		Status:   "ok",
		Received: data,
	}

	json.NewEncoder(w).Encode(resp)
}

func latestHandler(w http.ResponseWriter, r *http.Request) {
	setJSONHeaders(w)

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	latest := gpsHub.Latest()
	if latest == nil {
		http.Error(w, "no gps data received yet", http.StatusNotFound)
		return
	}

	resp := Response{
		Status:   "ok",
		Received: *latest,
	}

	json.NewEncoder(w).Encode(resp)
}

func wsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if !headerContainsToken(r.Header, "Connection", "Upgrade") ||
		!strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		http.Error(w, "websocket upgrade required", http.StatusBadRequest)
		return
	}

	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		http.Error(w, "missing Sec-WebSocket-Key", http.StatusBadRequest)
		return
	}

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "websocket hijacking not supported", http.StatusInternalServerError)
		return
	}

	conn, rw, err := hijacker.Hijack()
	if err != nil {
		log.Printf("websocket hijack failed: %v", err)
		return
	}

	if err := writeWebSocketHandshake(rw, key); err != nil {
		conn.Close()
		log.Printf("websocket handshake failed: %v", err)
		return
	}

	client := &WSClient{
		conn: conn,
		send: make(chan []byte, 8),
	}

	gpsHub.register <- client
	go client.writeLoop(gpsHub)
	go client.readLoop(gpsHub)
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	w.Write([]byte("OK"))
}

func setJSONHeaders(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Content-Type", "application/json")
}

func headerContainsToken(header http.Header, name string, token string) bool {
	for _, value := range header.Values(name) {
		for _, field := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(field), token) {
				return true
			}
		}
	}

	return false
}

func writeWebSocketHandshake(rw *bufio.ReadWriter, key string) error {
	accept := computeWebSocketAccept(key)
	response := fmt.Sprintf(
		"HTTP/1.1 101 Switching Protocols\r\n"+
			"Upgrade: websocket\r\n"+
			"Connection: Upgrade\r\n"+
			"Sec-WebSocket-Accept: %s\r\n\r\n",
		accept,
	)

	if _, err := rw.WriteString(response); err != nil {
		return err
	}

	return rw.Flush()
}

func computeWebSocketAccept(key string) string {
	const websocketGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	sum := sha1.Sum([]byte(key + websocketGUID))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func main() {
	go gpsHub.Run()

	http.HandleFunc("/gps", gpsHandler)
	http.HandleFunc("/latest", latestHandler)
	http.HandleFunc("/ws", wsHandler)
	http.HandleFunc("/health", healthHandler)

	addr := ":8080"

	log.Println("GPS Go server running on port 8080...")
	log.Println("Health check: http://SERVER_IP:8080/health")
	log.Println("GPS test: http://SERVER_IP:8080/gps?device=browser&gps_valid=true&lat=1.3521&lon=103.8198&sat=8&speed=0.5&altitude=10.0&hdop=0.8")
	log.Println("Latest GPS: http://SERVER_IP:8080/latest")
	log.Println("GPS WebSocket: ws://SERVER_IP:8080/ws")

	err := http.ListenAndServe(addr, nil)
	if err != nil {
		log.Fatal(err)
	}
}
