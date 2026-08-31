#include <WiFi.h>
#include <HTTPClient.h>
#include <TinyGPSPlus.h>
#include "config.h"

HardwareSerial GPS(1);
TinyGPSPlus gps;

// MAX-M10S TX/T -> ESP32 GPIO17
// MAX-M10S RX/R -> ESP32 GPIO18
#define GPS_RX_PIN 17
#define GPS_TX_PIN 18

// 你之前已经验证这个波特率能正常读出 NMEA
#define GPS_BAUD 38400

// 换成你的 EC2 公网 IP
const char* EC2_HOST = "18.138.225.204";
const int EC2_PORT = 8080;

unsigned long lastUploadTime = 0;
const unsigned long UPLOAD_INTERVAL_MS = 10000;

void connectWiFi() {
  WiFi.mode(WIFI_STA);
  WiFi.begin(WIFI_SSID, WIFI_PASSWORD);

  Serial.print("Connecting to WiFi");

  while (WiFi.status() != WL_CONNECTED) {
    delay(500);
    Serial.print(".");
  }

  Serial.println();
  Serial.println("WiFi connected!");
  Serial.print("ESP32 IP: ");
  Serial.println(WiFi.localIP());
}

void uploadGpsData() {
  if (WiFi.status() != WL_CONNECTED) {
    Serial.println("WiFi disconnected, reconnecting...");
    connectWiFi();
    return;
  }

  if (!gps.location.isValid()) {
    Serial.println("GPS location is not valid yet. Skip upload.");
    return;
  }

  if (gps.location.age() > 5000) {
    Serial.println("GPS location is too old. Skip upload.");
    return;
  }

  double lat = gps.location.lat();
  double lon = gps.location.lng();

  int sat = -1;
  if (gps.satellites.isValid()) {
    sat = gps.satellites.value();
  }

  double speedKmph = 0.0;
  if (gps.speed.isValid()) {
    speedKmph = gps.speed.kmph();
  }

  double altitudeM = 0.0;
  if (gps.altitude.isValid()) {
    altitudeM = gps.altitude.meters();
  }

  double hdop = 0.0;
  if (gps.hdop.isValid()) {
    hdop = gps.hdop.hdop();
  }

  String url = "http://";
  url += EC2_HOST;
  url += ":";
  url += EC2_PORT;
  url += "/gps?";
  url += "device=esp32s3";
  url += "&gps_valid=true";
  url += "&lat=";
  url += String(lat, 6);
  url += "&lon=";
  url += String(lon, 6);
  url += "&sat=";
  url += String(sat);
  url += "&speed=";
  url += String(speedKmph, 2);
  url += "&altitude=";
  url += String(altitudeM, 2);
  url += "&hdop=";
  url += String(hdop, 2);

  Serial.println();
  Serial.println("Uploading GPS data...");
  Serial.print("URL: ");
  Serial.println(url);

  HTTPClient http;
  http.begin(url);
  http.setTimeout(5000);

  int httpCode = http.GET();

  Serial.print("HTTP status code: ");
  Serial.println(httpCode);

  if (httpCode > 0) {
    String response = http.getString();
    Serial.println("Server response:");
    Serial.println(response);
  } else {
    Serial.print("HTTP request failed: ");
    Serial.println(http.errorToString(httpCode));
  }

  http.end();
}

void printGpsStatus() {
  Serial.println();
  Serial.println("----- GPS Status -----");

  Serial.print("Chars processed: ");
  Serial.println(gps.charsProcessed());

  Serial.print("Location valid: ");
  Serial.println(gps.location.isValid() ? "YES" : "NO");

  if (gps.location.isValid()) {
    Serial.print("Latitude: ");
    Serial.println(gps.location.lat(), 6);

    Serial.print("Longitude: ");
    Serial.println(gps.location.lng(), 6);
  }

  Serial.print("Satellites: ");
  if (gps.satellites.isValid()) {
    Serial.println(gps.satellites.value());
  } else {
    Serial.println("N/A");
  }

  Serial.print("HDOP: ");
  if (gps.hdop.isValid()) {
    Serial.println(gps.hdop.hdop());
  } else {
    Serial.println("N/A");
  }

  Serial.print("Speed km/h: ");
  if (gps.speed.isValid()) {
    Serial.println(gps.speed.kmph());
  } else {
    Serial.println("N/A");
  }

  Serial.print("Altitude m: ");
  if (gps.altitude.isValid()) {
    Serial.println(gps.altitude.meters());
  } else {
    Serial.println("N/A");
  }

  Serial.println("----------------------");
}

void setup() {
  Serial.begin(115200);
  delay(1500);

  Serial.println();
  Serial.println("==============================");
  Serial.println("ESP32-S3 MAX-M10S Cloud Uploader");
  Serial.println("==============================");

  GPS.begin(GPS_BAUD, SERIAL_8N1, GPS_RX_PIN, GPS_TX_PIN);

  connectWiFi();

  Serial.println("Waiting for GPS fix...");
}

void loop() {
  while (GPS.available()) {
    char c = GPS.read();
    gps.encode(c);
  }

  static unsigned long lastPrintTime = 0;
  if (millis() - lastPrintTime > 3000) {
    lastPrintTime = millis();
    printGpsStatus();
  }

  if (millis() - lastUploadTime > UPLOAD_INTERVAL_MS) {
    lastUploadTime = millis();
    uploadGpsData();
  }
}