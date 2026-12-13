// Portal KRS Mini - backend
// API kecil tanpa library tambahan (hanya standard library Go).
//
// Endpoint:
//
//	GET  /healthz         -> "ok" (untuk readiness & liveness probe)
//	GET  /api/info        -> nama Pod, versi, waktu, status Redis
//	POST /api/kunjungan   -> menambah penghitung pengunjung di Redis
//	GET  /api/beban?ms=N  -> membuat CPU sibuk selama N milidetik (uji HPA)
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // zona waktu ikut di dalam biner (image scratch tidak punya tzdata)
)

// version diisi saat build: go build -ldflags "-X main.version=v2"
var version = "v1"

var (
	podName   string
	redisAddr string
)

func main() {
	podName, _ = os.Hostname()
	redisAddr = getenv("REDIS_ADDR", "redis:6379")
	port := getenv("PORT", "8080")

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/api/info", handleInfo)
	mux.HandleFunc("/api/kunjungan", handleKunjungan)
	mux.HandleFunc("/api/beban", handleBeban)

	log.Printf("Portal KRS backend %s berjalan di Pod %s, port %s (redis: %s)", version, podName, port, redisAddr)
	log.Fatal(http.ListenAndServe(":"+port, logRequest(mux)))
}

func handleInfo(w http.ResponseWriter, r *http.Request) {
	redisStatus := "terhubung"
	if err := redisPing(); err != nil {
		redisStatus = "gagal: " + err.Error()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"pod":     podName,
		"versi":   version,
		"waktu":   time.Now().Format("15:04:05"),
		"redis":   redisStatus,
		"layanan": "portal-krs-backend",
	})
}

func handleKunjungan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "gunakan metode POST"})
		return
	}
	total, err := redisIncr("portal-krs:kunjungan")
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": "redis tidak bisa dihubungi: " + err.Error(),
			"pod":   podName,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"kunjungan": total, "pod": podName, "versi": version})
}

// handleBeban menyibukkan CPU, mirip php-apache di contoh resmi HPA.
func handleBeban(w http.ResponseWriter, r *http.Request) {
	ms, err := strconv.Atoi(r.URL.Query().Get("ms"))
	if err != nil || ms <= 0 {
		ms = 200
	}
	if ms > 2000 {
		ms = 2000
	}
	start := time.Now()
	deadline := start.Add(time.Duration(ms) * time.Millisecond)
	x := 0.0
	for time.Now().Before(deadline) {
		for i := 0; i < 10000; i++ {
			x += math.Sqrt(float64(i))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"pod":        podName,
		"versi":      version,
		"ms":         time.Since(start).Milliseconds(),
		"hasil":      int64(x) % 1000,
		"keterangan": "CPU sudah disibukkan",
	})
}

// ---------- Klien Redis mini (protokol RESP) ----------
// Cukup untuk PING dan INCR, supaya backend tidak butuh library pihak ketiga.

func redisCommand(args ...string) (string, error) {
	conn, err := net.DialTimeout("tcp", redisAddr, 800*time.Millisecond)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(time.Second))

	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := conn.Write([]byte(b.String())); err != nil {
		return "", err
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return "", errors.New("balasan kosong dari redis")
	}
	switch line[0] {
	case '+', ':':
		return line[1:], nil
	case '-':
		return "", errors.New(line[1:])
	default:
		return "", fmt.Errorf("balasan redis tidak dikenal: %q", line)
	}
}

func redisPing() error {
	reply, err := redisCommand("PING")
	if err != nil {
		return err
	}
	if reply != "PONG" {
		return fmt.Errorf("balasan PING tidak terduga: %s", reply)
	}
	return nil
}

func redisIncr(key string) (int64, error) {
	reply, err := redisCommand("INCR", key)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(reply, 10, 64)
}

// ---------- Utilitas ----------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func logRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if r.URL.Path != "/healthz" {
			log.Printf("%s %s dari %s (%s)", r.Method, r.URL.RequestURI(), r.RemoteAddr, time.Since(start).Round(time.Millisecond))
		}
	})
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
