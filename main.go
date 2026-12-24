// Command http-anatomy serves the HTMX "HTTP anatomy" teaching app.
package main

import (
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"http-anatomy/internal/store"
	"http-anatomy/internal/web"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: web.NewServer(store.New()),
		// The path and some headers stay in the inspector log, so their size counts
		// toward memory. net/http allows 4 KB on top of this.
		MaxHeaderBytes: 4 << 10,
		ReadTimeout:    15 * time.Second,
		WriteTimeout:   15 * time.Second,
		IdleTimeout:    2 * time.Minute, // longer than the proxy keeps idle connections
	}

	log.Printf("http-anatomy listening on:")
	log.Printf("  local:   http://localhost:%s", port)
	if ip := lanIP(); ip != "" {
		log.Printf("  network: http://%s:%s", ip, port)
	}

	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

// lanIP returns the host's primary non-loopback IPv4 address, or "" if none.
func lanIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ip4 := ipnet.IP.To4(); ip4 != nil {
				return ip4.String()
			}
		}
	}
	return ""
}
