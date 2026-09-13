package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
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
