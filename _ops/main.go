// Site and first-party aggregate statistics. The data volume and password
// are never under the document root. Request details are not persisted.
package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed dashboard.html metrics.js
var panels embed.FS
var cn = time.FixedZone("CST", 8*3600)

type Day struct {
	Events   map[string]int `json:"events"`
	Pages    map[string]int `json:"pages"`
	Devices  map[string]int `json:"devices"`
	Channels map[string]int `json:"channels"`
	Intent   map[string]int `json:"intent"`
	Consult  map[string]int `json:"consult"`
}
type Store struct {
	mu    sync.Mutex
	Days  map[string]*Day
	File  string
	dirty bool
}

func tally() map[string]int  { return make(map[string]int) }
func day(t time.Time) string { return t.In(cn).Format("2006-01-02") }
func (s *Store) add(fields []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	k := day(now)
	d := s.Days[k]
	if d == nil {
		d = &Day{tally(), tally(), tally(), tally(), tally(), tally()}
		s.Days[k] = d
		cutoff := day(now.AddDate(0, 0, -364))
		for date := range s.Days {
			if date < cutoff {
				delete(s.Days, date)
			}
		}
	}
	event, page, device, channel, intent := fields[1], fields[2], fields[3], fields[4], fields[5]
	d.Events[event]++
	if event == "view" {
		d.Pages[page]++
		d.Devices[device]++
		d.Channels[channel]++
	}
	if event == "wechat" {
		d.Intent[intent]++
		d.Consult[page]++
	}
	s.dirty = true
}
func (s *Store) save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.dirty {
		return nil
	}
	body, e := json.Marshal(s.Days)
	if e != nil {
		return e
	}
	if e = os.WriteFile(s.File+".tmp", body, 0600); e != nil {
		return e
	}
	if e = os.Rename(s.File+".tmp", s.File); e != nil {
		return e
	}
	s.dirty = false
	return nil
}

var payload = regexp.MustCompile("^(view|daily|wechat|qr|phone|copy|swap|sell|faq|search)\\|(home|custom|exchange|recycle|verify|repair|craft)\\|(mobile|desktop)\\|(direct|internal|search|wechat|other)\\|(buy|exchange|recycle|repair|general)$")

type Asset struct {
	data, packed  []byte
	content, etag string
}

func buildAsset(name string, body []byte) Asset {
	var packed bytes.Buffer
	if strings.HasSuffix(name, ".html") || strings.HasSuffix(name, ".js") || strings.HasSuffix(name, ".css") {
		z := gzip.NewWriter(&packed)
		z.Write(body)
		z.Close()
	}
	content := mime.TypeByExtension(filepath.Ext(name))
	if strings.HasSuffix(name, ".webp") {
		content = "image/webp"
	}
	if content == "" {
		content = "text/plain; charset=utf-8"
	}
	return Asset{body, packed.Bytes(), content, fmt.Sprintf("W/\"%x\"", sha256.Sum256(body))}
}
func (a Asset) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", a.content)
	w.Header().Set("ETag", a.etag)
	w.Header().Set("Vary", "Accept-Encoding")
	if r.Header.Get("If-None-Match") == a.etag {
		w.WriteHeader(304)
		return
	}
	body := a.data
	if len(a.packed) > 0 && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		body = a.packed
		w.Header().Set("Content-Encoding", "gzip")
	}
	w.Header().Set("Content-Length", fmt.Sprint(len(body)))
	if r.Method != "HEAD" {
		w.Write(body)
	}
}
func readAssets() map[string]Asset {
	items := map[string]Asset{}
	for _, p := range []string{"*.html", "*.css", "guide.js", "robots.txt", "sitemap.xml", "assets/*.webp", "assets/*.jpg", "assets/*.png", "assets/OFL.txt"} {
		paths, _ := filepath.Glob("site/" + p)
		for _, f := range paths {
			b, err := os.ReadFile(f)
			if err != nil {
				log.Fatal(err)
			}
			if bytes.Contains(b, []byte("data-site=\"yes\"")) {
				b = bytes.Replace(b, []byte("</body>"), []byte("<script src=\"/metrics.js?v=1\" defer></script></body>"), 1)
				b = bytes.Replace(b, []byte("<div class=\"legal\">"), []byte("<div class=\"legal\"><button type=\"button\" id=\"privacyStats\" style=\"font-size:12px;min-height:32px\">访问统计说明</button>"), 1)
			}
			items[strings.TrimPrefix(f, "site")] = buildAsset(f, b)
		}
	}
	if _, ok := items["/index.html"]; !ok {
		log.Fatal("missing site")
	}
	items["/"] = items["/index.html"]
	script, _ := panels.ReadFile("metrics.js")
	items["/metrics.js"] = buildAsset("metrics.js", script)
	return items
}
func handler(s *Store, secret []byte) http.Handler {
	assets := readAssets()
	dashboard, _ := panels.ReadFile("dashboard.html")
	passwordHash := sha256.Sum256(secret)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cache-Control", "no-store")
		path := r.URL.Path
		if path == "/_measure" {
			if r.Method != "POST" {
				w.WriteHeader(405)
				return
			}
			if r.Header.Get("Origin") != "https://honglang.online" || r.Header.Get("X-HL-Event") != "1" || r.URL.RawQuery != "" {
				w.WriteHeader(403)
				return
			}
			data, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 100))
			fields := payload.FindStringSubmatch(string(data))
			if e != nil || fields == nil {
				w.WriteHeader(400)
				return
			}
			s.add(fields)
			w.WriteHeader(204)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			w.WriteHeader(405)
			return
		}
		if path == "/insights" || strings.HasPrefix(path, "/insights/") {
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
			user, pwd, ok := r.BasicAuth()
			a := sha256.Sum256([]byte(pwd))
			if !ok || user != "honglang" || subtle.ConstantTimeCompare(a[:], passwordHash[:]) != 1 {
				w.Header().Set("WWW-Authenticate", `Basic realm="Hong Lang Analytics", charset="UTF-8"`)
				w.WriteHeader(401)
				return
			}
			if path == "/insights/report" {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				s.mu.Lock()
				b, _ := json.Marshal(map[string]any{"today": day(time.Now()), "days": s.Days})
				s.mu.Unlock()
				w.Write(b)
				return
			}
			if path != "/insights" && path != "/insights/" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(dashboard)
			return
		}
		if path == "/_health" {
			w.Write([]byte("ready"))
			return
		}
		if item, ok := assets[path]; ok {
			w.Header().Set("Cache-Control", "no-cache")
			if strings.HasPrefix(path, "/assets/") {
				w.Header().Set("Cache-Control", "public,max-age=86400")
			}
			item.serve(w, r)
			return
		}
		http.NotFound(w, r)
	})
}
func main() {
	file := os.Getenv("STATS_FILE")
	if file == "" {
		file = "/data/aggregate.json"
	}
	passFile := os.Getenv("ADMIN_FILE")
	if passFile == "" {
		passFile = "/run/insights"
	}
	pass, e := os.ReadFile(passFile)
	pass = bytes.TrimSpace(pass)
	if e != nil || len(pass) < 24 {
		log.Fatal("No dashboard credential")
	}
	s := &Store{Days: make(map[string]*Day), File: file}
	if data, e := os.ReadFile(file); e == nil {
		if json.Unmarshal(data, &s.Days) != nil || s.Days == nil {
			log.Fatal("invalid aggregate file")
		}
	} else if !os.IsNotExist(e) {
		log.Fatal(e)
	}
	addr := os.Getenv("BIND")
	if addr == "" {
		addr = ":8080"
	}
	srv := &http.Server{Addr: addr, Handler: handler(s, pass), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 7 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 16384}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	go func() {
		if e := srv.ListenAndServe(); !errors.Is(e, http.ErrServerClosed) {
			log.Fatal(e)
		}
	}()
	tick := time.NewTicker(2 * time.Second)
	for {
		select {
		case <-tick.C:
			if err := s.save(); err != nil {
				log.Print("Cannot save aggregate counts")
			}
		case <-ctx.Done():
			wait, stop := context.WithTimeout(context.Background(), 7*time.Second)
			srv.Shutdown(wait)
			stop()
			if e := s.save(); e != nil {
				log.Fatal(e)
			}
			return
		}
	}
}
