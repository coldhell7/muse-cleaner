//go:build !windows

package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/dalroot/muse-cleaner/pkg/macos"
)

//go:embed index.html jolly.png
var assets embed.FS

// instance identifies the running web interface so a second start reuses it.
type instance struct {
	Addr  string `json:"addr"`
	Token string `json:"token"`
}

func (i instance) url() string { return "http://" + i.Addr + "/#" + i.Token }

func instancePath() (string, error) {
	dir, err := macos.StateDir()
	return filepath.Join(dir, "gui.json"), err
}

// localClient ignores proxy variables: the interface is always local.
var localClient = &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{}}

func runningInstance() (inst instance, ok bool) {
	path, err := instancePath()
	if err != nil {
		return inst, false
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &inst) != nil {
		return inst, false
	}
	req, err := http.NewRequest(http.MethodPost, "http://"+inst.Addr+"/api/state", strings.NewReader("{}"))
	if err != nil {
		return inst, false
	}
	req.Header.Set("X-Token", inst.Token)
	resp, err := localClient.Do(req)
	if err != nil {
		return inst, false
	}
	resp.Body.Close()
	return inst, resp.StatusCode == http.StatusOK
}

func openBrowser(url string) error { return exec.Command("/usr/bin/open", url).Run() }

// openGUI shows the running interface or starts one in the background. The
// app process itself ends at once, so a later double-click works again.
func openGUI() error {
	if inst, ok := runningInstance(); ok {
		return openBrowser(inst.url())
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self, "serve")
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start()
}

type server struct {
	inst instance

	mu       sync.Mutex
	busy     string // name of the running operation
	steps    []stepState
	verdict  string
	output   string
	failed   bool
	guarding bool
	stop     context.CancelFunc // stops the guard
	guardEnd chan struct{}
	lastSeen time.Time

	quit     chan struct{}
	quitOnce sync.Once
}

type stepState struct {
	Label  string   `json:"label"`
	State  string   `json:"state"`
	Detail string   `json:"detail"`
	Info   []string `json:"info"`
}

func newServer(addr string) *server {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	s := &server{inst: instance{addr, hex.EncodeToString(b)}, lastSeen: time.Now(), quit: make(chan struct{})}
	s.resetSteps()
	return s
}

func (s *server) resetSteps() {
	s.steps = nil
	for _, l := range macos.Steps {
		s.steps = append(s.steps, stepState{Label: l, State: "idle"})
	}
}

func serve(noBrowser bool) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	s := newServer(ln.Addr().String())
	path, err := instancePath()
	if err != nil {
		return err
	}
	data, _ := json.Marshal(s.inst)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	defer os.Remove(path)
	srv := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second}
	go s.idleExit()
	go func() {
		<-s.quit
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()
	if noBrowser {
		fmt.Println(s.inst.url())
	} else if err := openBrowser(s.inst.url()); err != nil {
		return err
	}
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// idleExit ends the background process once no page is open and nothing is
// running. Browsers throttle hidden tabs to about one timer per minute.
func (s *server) idleExit() {
	for range time.Tick(15 * time.Second) {
		s.mu.Lock()
		idle := s.busy == "" && !s.guarding && time.Since(s.lastSeen) > 4*time.Minute
		s.mu.Unlock()
		if idle {
			s.quitOnce.Do(func() { close(s.quit) })
			return
		}
	}
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", asset("index.html", "text/html; charset=utf-8"))
	mux.HandleFunc("GET /jolly.png", asset("jolly.png", "image/png"))
	mux.HandleFunc("POST /api/state", s.state)
	mux.HandleFunc("POST /api/status", func(w http.ResponseWriter, _ *http.Request) { reply(w, macos.GetStatus()) })
	mux.HandleFunc("POST /api/run", s.runOp)
	mux.HandleFunc("POST /api/quit", s.quitNow)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		// The Host check defeats DNS rebinding; the token (kept in the URL
		// fragment, sent as a custom header) keeps other sites and other
		// local users out.
		if r.Host != s.inst.Addr {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Token")), []byte(s.inst.Token)) != 1 {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			s.mu.Lock()
			s.lastSeen = time.Now()
			s.mu.Unlock()
			r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		}
		mux.ServeHTTP(w, r)
	})
}

func asset(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		data, _ := assets.ReadFile(name)
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(data)
	}
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (s *server) state(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reply(w, map[string]any{
		"version": Version, "busy": s.busy, "steps": s.steps, "verdict": s.verdict,
		"output": s.output, "failed": s.failed, "guarding": s.guarding,
	})
}

func (s *server) quitNow(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy != "" {
		http.Error(w, "an operation is still running", http.StatusConflict)
		return
	}
	s.busy = "quit"
	reply(w, true)
	s.quitOnce.Do(func() { close(s.quit) })
}

func (s *server) runOp(w http.ResponseWriter, r *http.Request) {
	var req struct{ Op, Path string }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	ops := map[string]func() (string, string, error){
		"autofix": s.autofix,
		"doctor":  func() (string, string, error) { return "Doctor finished.", macos.Doctor(), nil },
		"verify": func() (string, string, error) {
			a, sess, err := macos.Verify()
			if err != nil {
				return "", "", err
			}
			if !sess.TUN && len(a.Bypass) > 0 {
				return "", a.Format(false), fmt.Errorf("%d direct connection(s) found", len(a.Bypass))
			}
			return "Verify finished.", a.Format(sess.TUN), nil
		},
		"rollback": func() (string, string, error) {
			s.stopGuard()
			msg, err := macos.Rollback()
			return msg, "", err
		},
		"clean":        func() (string, string, error) { return cleanOp(false, false) },
		"cleanSession": func() (string, string, error) { return cleanOp(false, true) },
		"cleanRestore": func() (string, string, error) { return cleanOp(true, false) },
		"report": func() (string, string, error) {
			return "Support report ready. Personal details are redacted; review it before sharing.", macos.SupportReport(Version), nil
		},
		"shortcut": func() (string, string, error) {
			link, err := shortcut()
			if err != nil {
				return "", "", err
			}
			return "Shortcut created: " + link, "", nil
		},
		"setApp": func() (string, string, error) {
			return "Muse location saved.", "", macos.SetAppPath(req.Path)
		},
	}
	op, ok := ops[req.Op]
	if !ok {
		http.Error(w, "unknown operation", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy != "" {
		http.Error(w, "busy", http.StatusConflict)
		return
	}
	s.busy, s.verdict, s.output, s.failed = req.Op, "", "", false
	go func() {
		verdict, output, err := op()
		if err != nil && verdict == "" {
			verdict = "Failed: " + err.Error()
		}
		s.mu.Lock()
		s.busy, s.verdict, s.output, s.failed = "", verdict, output, err != nil
		s.mu.Unlock()
	}()
	reply(w, true)
}

func cleanOp(restore, session bool) (string, string, error) {
	out, err := clean(restore, session, false)
	return "Done.", out, err
}

func (s *server) autofix() (string, string, error) {
	s.stopGuard()
	s.mu.Lock()
	s.resetSteps()
	s.mu.Unlock()
	verdict, sess, err := macos.AutoFix(func(ev macos.Event) {
		s.mu.Lock()
		defer s.mu.Unlock()
		st := &s.steps[ev.Index-1]
		if ev.State == "info" {
			st.Info = append(st.Info, ev.Detail)
			return
		}
		st.State, st.Detail = ev.State, ev.Detail
	})
	if err == nil {
		s.startGuard(*sess)
	}
	return verdict, "", err
}

func (s *server) startGuard(sess macos.Session) {
	ctx, cancel := context.WithCancel(context.Background())
	end := make(chan struct{})
	s.mu.Lock()
	s.guarding, s.stop, s.guardEnd = true, cancel, end
	s.mu.Unlock()
	go func() {
		defer close(end)
		msg := macos.Guard(ctx, sess)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.guarding = false
		s.lastSeen = time.Now()
		if msg != "" {
			s.verdict, s.failed = msg, strings.HasPrefix(msg, "GUARD:")
		}
	}()
}

func (s *server) stopGuard() {
	s.mu.Lock()
	stop, end := s.stop, s.guardEnd
	s.stop, s.guardEnd = nil, nil
	s.mu.Unlock()
	if stop != nil {
		stop()
		<-end
	}
}
