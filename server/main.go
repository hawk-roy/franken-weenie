package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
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

	resp := Response{
		Status:   "ok",
		Received: data,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	w.Write([]byte("OK"))
}

func main() {
	http.HandleFunc("/gps", gpsHandler)
	http.HandleFunc("/health", healthHandler)

	addr := ":8080"

	log.Println("GPS Go server running on port 8080...")
	log.Println("Health check: http://SERVER_IP:8080/health")
	log.Println("GPS test: http://SERVER_IP:8080/gps?device=browser&gps_valid=true&lat=1.3521&lon=103.8198&sat=8&speed=0.5&altitude=10.0&hdop=0.8")

	err := http.ListenAndServe(addr, nil)
	if err != nil {
		log.Fatal(err)
	}
}
