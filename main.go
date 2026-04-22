package main

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"time"

	"github.com/klauspost/compress/zstd"
)

var dbNameRegex = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.\-]{0,62}$`)

func main() {
	buf := make([]byte, 18)
	if _, err := rand.Read(buf); err != nil {
		log.Fatalf("generate random path: %v", err)
	}
	path := "/" + base64.RawURLEncoding.EncodeToString(buf)

	port := os.Getenv("PG_DUMP_PORT")
	if port == "" {
		port = "8080"
	}

	defaultDB := os.Getenv("POSTGRES_DB")
	hint := path + "?db=<dbname>"
	if defaultDB != "" {
		hint = path + "?db=" + defaultDB
	}
	fmt.Fprintf(os.Stdout, "pg-dump-server: http://<host>:%s%s\n", port, hint)
	os.Stdout.Sync()

	mux := http.NewServeMux()
	mux.HandleFunc(path, handleDump)

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 0,
	}
	log.Fatal(srv.ListenAndServe())
}

func handleDump(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	db := r.URL.Query().Get("db")
	if db == "" {
		db = os.Getenv("POSTGRES_DB")
	}
	if !dbNameRegex.MatchString(db) {
		http.Error(w, "invalid or missing db parameter", http.StatusBadRequest)
		return
	}

	user := os.Getenv("POSTGRES_USER")
	if user == "" {
		user = "postgres"
	}

	cmd := exec.CommandContext(r.Context(), "pg_dump",
		"-h", "127.0.0.1",
		"-p", "5432",
		"-U", user,
		"-d", db,
		"-Fc",
		"--compress=0",
		"--no-password",
	)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	if pw := os.Getenv("POSTGRES_PASSWORD"); pw != "" {
		cmd.Env = append(cmd.Env, "PGPASSWORD="+pw)
	}
	cmd.Stderr = os.Stderr

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		http.Error(w, "pg_dump pipe: "+err.Error(), http.StatusInternalServerError)
		return
	}

	if err := cmd.Start(); err != nil {
		http.Error(w, "pg_dump start: "+err.Error(), http.StatusInternalServerError)
		return
	}

	filename := fmt.Sprintf("%s-%s.dump.zst", db, time.Now().UTC().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/zstd")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")

	zw, err := zstd.NewWriter(w)
	if err != nil {
		log.Printf("zstd writer: %v", err)
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return
	}

	copyErr := copyStream(zw, stdout)
	closeErr := zw.Close()
	waitErr := cmd.Wait()

	if copyErr != nil || closeErr != nil || waitErr != nil {
		log.Printf("dump finished with issues: copy=%v zstdClose=%v pg_dump=%v db=%s remote=%s",
			copyErr, closeErr, waitErr, db, r.RemoteAddr)
		return
	}
	log.Printf("dump ok: db=%s remote=%s", db, r.RemoteAddr)
}

func copyStream(dst io.Writer, src io.Reader) error {
	_, err := io.Copy(dst, src)
	return err
}
