package main

import (
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/necmettindev/randomstring"
)

const (
	defaultDataDir    = "data"
	maxFileSize       = 1024 * 1024 * 10 // 10MB cap, actual files may be smaller
	defaultDomainName = "localhost"
	defaultHTTPPort   = "8080"
	defaultTCPPort    = "9999"

	// How long to wait for more data before considering an upload finished.
	// Many nc clients never close the connection on their own after stdin
	// EOF, so we can't just block until EOF; this resets on every chunk
	// received, so it only limits pauses between chunks, not total transfer time.
	idleTimeout = 500 * time.Millisecond
)

var (
	dataDir    string
	domainName string
	httpPort   string
	tcpPort    string
)

//go:embed static/index.html
var indexHTMLSource string

var indexTemplate = template.Must(template.New("index").Parse(indexHTMLSource))

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}

// -------- TCP SERVER --------

// Handles incoming requests.
func handleRequest(conn net.Conn) {
	defer conn.Close()

	data, err := readUpload(conn)
	if err != nil {
		fmt.Println("Error reading:", err.Error())
		return
	}

	filename, err := generateSlug()
	if err != nil {
		fmt.Println("Error generating slug:", err.Error())
		return
	}

	writeFile(data, filename)
	fmt.Printf("Wrote file: %s (%d bytes)\n", filename, len(data))

	conn.Write([]byte(fileURL(filename) + "\n"))

	// If the client had more to send than the cap, it's still writing to
	// the socket. Closing now, with unread bytes sitting in the kernel's
	// receive buffer, causes a TCP RST that can drop our response before
	// the client reads it. Drain and discard the rest first.
	if len(data) >= maxFileSize {
		drainConn(conn)
	}
}

// readUpload reads from conn until maxFileSize is reached, the connection
// is closed, or idleTimeout passes without any new data arriving — whichever
// comes first. The idle timeout is what lets clients that never close their
// end of the connection (e.g. nc without -q) still complete an upload.
func readUpload(conn net.Conn) ([]byte, error) {
	var data []byte
	buf := make([]byte, 64*1024)

	for len(data) < maxFileSize {
		conn.SetReadDeadline(time.Now().Add(idleTimeout))
		n, err := conn.Read(buf)
		if n > 0 {
			remaining := maxFileSize - len(data)
			if n > remaining {
				n = remaining
			}
			data = append(data, buf[:n]...)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				break
			}
			return data, err
		}
	}

	return data, nil
}

// drainConn reads and discards any data the client still has queued past
// the upload cap, up to another maxFileSize worth, so that closing the
// connection doesn't reset it and drop the response already sent.
func drainConn(conn net.Conn) {
	buf := make([]byte, 64*1024)
	drained := 0
	for drained < maxFileSize {
		conn.SetReadDeadline(time.Now().Add(idleTimeout))
		n, err := conn.Read(buf)
		drained += n
		if err != nil {
			return
		}
	}
}

func generateSlug() (string, error) {
	return randomstring.GenerateString(
		randomstring.GenerationOptions{Length: 5})
}

func writeFile(data []byte, slug string) {
	path := filepath.Join(dataDir, slug)
	f, err := os.Create(path)
	check(err)
	defer f.Close()

	_, err = f.Write(data)
	check(err)

	f.Sync()
}

func TcpServer() {
	server, err := net.Listen("tcp", ":"+tcpPort)
	if err != nil {
		fmt.Println("Error listening:", err.Error())
		os.Exit(1)
	}

	// Close the listener when the application closes.
	defer server.Close()
	fmt.Println("Listening on :" + tcpPort)
	for {
		// Accept a connection.
		conn, err := server.Accept()
		if err != nil {
			fmt.Println("Error accepting: ", err.Error())
			os.Exit(1)
		}
		fmt.Println("Connection accepted")

		// Handle the connection in a new goroutine.
		go handleRequest(conn)
	}
}

// -------- END TCP SERVER --------

// -------- HTTP SERVER --------

func baseURL() string {
	if httpPort != "80" {
		return "http://" + domainName + ":" + httpPort
	}
	return "http://" + domainName
}

func fileURL(slug string) string {
	return baseURL() + "/" + slug
}

func homepageHandler(w http.ResponseWriter, r *http.Request) {
	data := struct {
		DomainName string
		TCPPort    string
		BaseURL    string
	}{
		DomainName: domainName,
		TCPPort:    tcpPort,
		BaseURL:    baseURL(),
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := indexTemplate.Execute(w, data); err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
	}
}

func fileHandler(w http.ResponseWriter, r *http.Request) {
	slug := r.URL.Path
	fmt.Printf("Received HTTP request: %s\n", slug)

	path := filepath.Join(dataDir, slug)
	data, err := os.ReadFile(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	w.Write(data)
}

func httpServer() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", homepageHandler)
	mux.HandleFunc("/{slug...}", fileHandler)

	fmt.Println("Listening on :" + httpPort)
	http.ListenAndServe(":"+httpPort, mux)
}

// -------- END HTTP SERVER --------

func cleanup() {
	for {
		time.Sleep(30 * time.Minute)
		cleanupFiles()
	}
}

func cleanupFiles() {
	files, err := os.ReadDir(dataDir)
	check(err)

	for _, file := range files {
		// Skip dotfiles such as .gitkeep.
		if strings.HasPrefix(file.Name(), ".") {
			continue
		}

		fileInfo, err := file.Info()
		check(err)

		if fileInfo.ModTime().Before(time.Now().Add(-24 * time.Hour)) {
			err := os.Remove(filepath.Join(dataDir, file.Name()))
			check(err)
		}
	}
}

// -------- MAIN FUNCTION --------

func main() {
	dataDir = getEnv("DATA_DIR", defaultDataDir)
	domainName = getEnv("DOMAIN_NAME", defaultDomainName)
	httpPort = getEnv("HTTP_PORT", defaultHTTPPort)
	tcpPort = getEnv("TCP_PORT", defaultTCPPort)

	check(os.MkdirAll(dataDir, 0o755))

	go httpServer()
	go TcpServer()
	go cleanup()

	// Block forever
	select {}
}
