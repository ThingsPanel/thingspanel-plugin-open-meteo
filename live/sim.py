#!/usr/bin/env python3
"""Standard-library Open-Meteo compatible HTTP simulator for local acceptance."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlparse, parse_qs
import json

HOST = "0.0.0.0"
PORT = 8080
CURRENT = {
    "time": "2026-12-27T12:00", "interval": 900,
    "temperature_2m": 23.4, "relative_humidity_2m": 56,
    "apparent_temperature": 23.1, "is_day": 1,
    "precipitation": 0.0, "rain": 0.0, "showers": 0.0, "snowfall": 0.0,
    "weather_code": 2, "cloud_cover": 25, "pressure_msl": 1012.4,
    "surface_pressure": 1008.7, "wind_speed_10m": 8.2,
    "wind_direction_10m": 135, "wind_gusts_10m": 12.6,
}
UNITS = {"temperature_2m": "°C", "relative_humidity_2m": "%", "apparent_temperature": "°C", "wind_speed_10m": "km/h", "wind_gusts_10m": "km/h", "precipitation": "mm", "rain": "mm", "showers": "mm", "snowfall": "cm", "pressure_msl": "hPa", "surface_pressure": "hPa"}

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        parsed = urlparse(self.path)
        if parsed.path != "/v1/forecast":
            self.send_error(404)
            return
        query = parse_qs(parsed.query)
        try:
            lat = float(query["latitude"][0]); lon = float(query["longitude"][0])
        except (KeyError, ValueError, IndexError):
            self.send_error(400, "latitude and longitude are required")
            return
        body = json.dumps({"latitude": lat, "longitude": lon, "current": CURRENT, "current_units": UNITS}).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, fmt, *args):
        print("sim-open-meteo: " + fmt % args, flush=True)

if __name__ == "__main__":
    print(f"Open-Meteo simulator listening on {HOST}:{PORT}", flush=True)
    ThreadingHTTPServer((HOST, PORT), Handler).serve_forever()
