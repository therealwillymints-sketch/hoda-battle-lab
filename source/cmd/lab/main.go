package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/* kit-screening.json owned.json presets.json
var assets embed.FS

type Snapshot struct {
	Status, Version, Error, Time string
 EngineRevision string
	Config                       Config
	Done                         int
	Rows                         []Result
	Elapsed                      float64
	Reranking                    bool
}
type Saved struct {
	Version string
 EngineRevision string
	Run     *Search
	Elapsed float64
}
type Record struct {
	Snapshot
	IDs []string
}

var mu sync.Mutex
var matrixRunning bool
var home, version, status, problem string
var engine *Engine
var current *Search
var elapsed float64
var history, counterHistory []Record
var seq uint64

func writeFile(name string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	p := filepath.Join(home, name)
	if err = os.WriteFile(p+".tmp", data, 0600); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}
func readFile(name string, v any) error {
	data, err := os.ReadFile(filepath.Join(home, name))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}
func loadActive() error {
	dir, v := ActiveData()
	e, err := LoadEngine(dir)
	if err != nil {
		return err
	}
	var screen struct {
		Excluded []string `json:"excluded_ids"`
	}
	raw, _ := assets.ReadFile("kit-screening.json")
	if err = json.Unmarshal(raw, &screen); err != nil {
		return err
	}
	excluded := map[string]bool{}
	for _, id := range screen.Excluded {
		excluded[id] = true
	}
	for i := range e.Cards {
		e.Cards[i].Screened = excluded[e.Cards[i].ID]
	}
	version = v
	engine = e
	current = nil
	elapsed = 0
	status = "idle"
	problem = ""
	var cp Saved
	if err = readFile("checkpoint.json", &cp); err == nil && cp.Version == v && cp.EngineRevision == "1.4.0" && cp.Run != nil && cp.Run.Done < cp.Run.Config.Battles {
		if _, err = NewSearch(cp.Run.Config, e.Cards); err == nil {
			current = cp.Run
			elapsed = cp.Elapsed
			status = "paused"
		}
	}
	if err == nil && cp.Run != nil && cp.EngineRevision!="1.4.0" {
 if e:=os.Rename(filepath.Join(home,"checkpoint.json"),filepath.Join(home,"checkpoint-legacy-"+time.Now().Format("20060102-150405")+".json"));e!=nil{return e}
 }
 return nil
}
func snapshot() Snapshot {
	v := Snapshot{Status: status, EngineRevision:"1.4.0", Error: problem, Version: version, Elapsed: elapsed, Time: time.Now().Format(time.RFC3339), Rows: []Result{}}
	if current != nil {
		v.Done = current.Done
		v.Config = current.Config
		v.Rows = append(v.Rows, current.Rows...)
		v.Reranking = current.Reranking
	}
	return v
}
func archive() error {
	ids := make([]string, len(engine.Cards))
	for i, c := range engine.Cards {
		ids[i] = c.ID
	}
	record := Record{snapshot(), ids}
	history = append([]Record{record}, history...)
	history = history[:min(len(history), 40)]
	if err := writeFile("history.json", history); err != nil {
		return err
	}
	if record.Config.Mode == "counter" && len(record.Rows) > 0 {
		counterHistory = retainCounter(counterHistory, record)
		return writeFile("counters.json", counterHistory)
	}
	return nil
}
func past() []Snapshot { return remapRecords(history) }
func remapRecords(records []Record) []Snapshot {
	ids := map[string]int{}
	for i, c := range engine.Cards {
		ids[c.ID] = i
	}
	out := []Snapshot{}
	for _, r := range records {
		v := r.Snapshot
		if v.Version != version {
			valid := true
			convert := func(i int) int {
				if i < 0 || i >= len(r.IDs) {
					return -1
				}
				if k, ok := ids[r.IDs[i]]; ok {
					return k
				}
				return -1
			}
			remap := func(t *Team) {
				for j, i := range t {
					t[j] = convert(i)
					if t[j] < 0 {
						valid = false
					}
				}
			}
			v.Rows = append([]Result{}, v.Rows...)
			for i := range v.Rows {
				remap(&v.Rows[i].Team)
			}
			if v.Config.Mode != "search" && v.Config.Mode != "counter" && v.Config.Mode != "boss_search" {
				remap(&v.Config.A)
			}
			if v.Config.Mode != "search" && v.Config.Mode != "boss" && v.Config.Mode != "boss_search" {
				remap(&v.Config.B)
			}
			if v.Config.Mode == "boss" || v.Config.Mode == "boss_search" {
				v.Config.Boss = convert(v.Config.Boss)
				if v.Config.Boss < 0 {
					valid = false
				}
			}
			v.Config.Pool = nil
			for _, i := range r.Config.Pool {
				if k := convert(i); k >= 0 {
					v.Config.Pool = append(v.Config.Pool, k)
				}
			}
			v.Config.OppPool = nil
			for _, i := range r.Config.OppPool {
				if k := convert(i); k >= 0 {
					v.Config.OppPool = append(v.Config.OppPool, k)
				}
			}
			if r.Config.Copies != nil {
				v.Config.Copies = map[int]int{}
				for i, n := range r.Config.Copies {
					if k := convert(i); k >= 0 {
						v.Config.Copies[k] = n
					}
				}
			}
			if !valid {
				continue
			}
		}
		out = append(out, v)
	}
	return out
}
func save() error { return writeFile("checkpoint.json", Saved{version,"1.4.0", current, elapsed}) }
func work(id uint64) {
	last := time.Now()
	for {
		mu.Lock()
		if id != seq || status != "running" {
			mu.Unlock()
			return
		}
		start := time.Now()
		err := current.Step(engine)
		elapsed += time.Since(start).Seconds()
		if err == nil && current.Done >= current.Config.Battles {
			status = "complete"
			err = archive()
			if err == nil {
				os.Remove(filepath.Join(home, "checkpoint.json"))
			}
		} else if err == nil && time.Since(last) > 3*time.Second {
			err = save()
			last = time.Now()
		}
		if err != nil {
			status = "error"
			problem = err.Error()
		}
		finished := status != "running"
		mu.Unlock()
		if finished {
			return
		}
		runtime.Gosched()
	}
}

var rosterFallback string

func action(w http.ResponseWriter, r *http.Request) (any, error) {
	path := strings.TrimPrefix(r.URL.Path, "/api/")
	if path == "owned" {
		b, _ := assets.ReadFile("owned.json")
		if info, err := os.Stat(rosterFallback); err == nil && info.Size() <= 16<<20 {
			if local, err := os.ReadFile(rosterFallback); err == nil && json.Valid(local) {
				b = local
			}
		}
		return json.RawMessage(b), nil
	}
	if path=="matrix" {
 if r.Method!="POST"{return nil,fmt.Errorf("POST required")}
 var req MatrixRequest
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,1<<20)).Decode(&req);err!=nil{return nil,err}
 mu.Lock()
 if status=="running"||status=="paused"||matrixRunning {mu.Unlock();return nil,fmt.Errorf("finish active simulation first")}
 matrixRunning=true; e:=engine;mu.Unlock()
 defer func(){mu.Lock();matrixRunning=false;mu.Unlock()}()
 return e.matrix(r.Context(),req)
 }
 mu.Lock()
 defer mu.Unlock()
 if matrixRunning && r.Method=="POST" {return nil,fmt.Errorf("matrix in progress")}
 switch path {
	case "catalog":
		return map[string]any{"Cards": engine.Cards, "Version": version, "CPUs": runtime.NumCPU(), "Gear":engine.gear}, nil
	case "state":
		return snapshot(), nil
	case "history":
		return past(), nil
	case "counters":
		parts := strings.Split(r.URL.Query().Get("team"), ",")
		var target Team
		if len(parts) != len(target) {
			return nil, fmt.Errorf("select a five-slot opponent")
		}
		for i, raw := range parts {
			id, err := strconv.Atoi(raw)
			if err != nil || id < 0 || id >= len(engine.Cards) || engine.Cards[id].Giant != (i == 4) {
				return nil, fmt.Errorf("invalid opponent slot %d", i+1)
			}
			target[i] = id
		}
		return countersFor(target), nil
	case "update/status":
		return Updates("status", nil)
	}
	if r.Method != "POST" {
		return nil, fmt.Errorf("POST required")
	}
	switch path {
	case "start":
		if status == "running" || status == "paused" {
			return nil, fmt.Errorf("Stop or finish the active run first")
		}
		var c Config
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&c); err != nil {
			return nil, err
		}
		if c.Battles > 2000000000 || c.Workers > 128 || c.Rounds > 100 || c.PowerPct < -99 || c.HealthPct < -99 || c.PowerPct > 10000 || c.HealthPct > 10000 || c.HP > 1000000000000 || c.Power > 1000000000 {
			return nil, fmt.Errorf("Settings outside supported limits")
		}
		if err := engine.validateConfig(c); err != nil {return nil,err}; run, err := NewSearch(c, engine.Cards)
		if err != nil {
			return nil, err
		}
		current = run
		elapsed = 0
		problem = ""
		status = "paused"
		if err = save(); err != nil {
			return nil, err
		}
		fallthrough
	case "resume":
		if status != "paused" {
			return nil, fmt.Errorf("No paused run")
		}
		seq++
		status = "running"
		go work(seq)
	case "pause":
		if status == "running" {
			status = "paused"
			seq++
			if err := save(); err != nil {
				return nil, err
			}
		}
	case "stop":
		if current != nil && (status == "paused" || status == "running") {
			status = "stopped"
			seq++
			if current.Done > 0 {
				if err := archive(); err != nil {
					return nil, err
				}
			}
			os.Remove(filepath.Join(home, "checkpoint.json"))
		}
	default:
		if !strings.HasPrefix(path, "update/") {
			return nil, fmt.Errorf("Unknown action")
		}
		if status == "running" || status == "paused" {
			return nil, fmt.Errorf("Finish or stop your checkpointed run before changing data")
		}
		result, err := Updates(strings.TrimPrefix(path, "update/"), http.MaxBytesReader(w, r.Body, 50<<20))
		if err == nil {
			if _, v := ActiveData(); v != version {
				err = loadActive()
			}
		}
		return result, err
	}
	return map[string]bool{"OK": true}, nil
}
func main() {
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	dir := filepath.Dir(exe)
	data := filepath.Join(dir, "data")
	if p := os.Getenv("HODA_DATA"); p != "" {
		data = p
	}
	rosterFallback = filepath.Join(data, "owned-roster.json")
	home = os.Getenv("HODA_HOME")
	if home == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			log.Fatal(err)
		}
		home = filepath.Join(base, "HoDA-Lab")
	}
	if len(os.Args) > 1 && os.Args[1] == "--benchmark" {
		if err = InitUpdates(home, data); err != nil {
			log.Fatal(err)
		}
		dir, _ := ActiveData()
		e, err := LoadEngine(dir)
		if err != nil {
			log.Fatal(err)
		}
		if err = runBenchmark(e); err != nil {
			log.Fatal(err)
		}
		return
	}
	addr := "127.0.0.1:49736"
	if p := os.Getenv("HODA_PORT"); p != "" {
		addr = "127.0.0.1:" + p
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal("Lab already open or port unavailable. Try http://", addr, " ", err)
	}
	addr = l.Addr().String()
	url := "http://" + addr
	if err = InitUpdates(home, data); err != nil {
		log.Fatal(err)
	}
	if err = loadActive(); err != nil {
		log.Fatal(err)
	}
	if status != "paused" && updatesState.Auto {
		fmt.Println("Checking combat data…")
		if _, err := Updates("auto", nil); err != nil {
			log.Print(err)
		} else if _, v := ActiveData(); v != version {
			if err = loadActive(); err != nil {
				log.Fatal(err)
			}
		}
	}
	_ = readFile("history.json", &history)
	_ = readFile("counters.json", &counterHistory)
	ui, _ := fs.Sub(assets, "web")
	static := http.FileServer(http.FS(ui))
	server := http.Server{ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != url) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "Local access only", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			static.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		v, err := action(w, r)
		if err != nil {
			w.WriteHeader(400)
			v = map[string]string{"Error": err.Error()}
		}
		json.NewEncoder(w).Encode(v)
	})}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	parentClosed := make(chan struct{})
	if os.Getenv("HODA_DESKTOP") == "1" {
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			close(parentClosed)
		}()
	}
	go func() {
		select {
		case <-ch:
		case <-parentClosed:
		}
		mu.Lock()
		if status == "running" {
			status = "paused"
			seq++
			if err := save(); err != nil {
				log.Print(err)
			}
		}
		mu.Unlock()
		server.Close()
	}()
	fmt.Printf("HoDA Simulation Lab 1.4  •  %d heroes  •  %s\n", len(engine.Cards), version)
	fmt.Printf("HODA_READY %s\n", url)
	if runtime.GOOS == "windows" && len(os.Args) > 1 && os.Args[1] == "--browser" && os.Getenv("HODA_SILENT") == "" {
		exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()
	}
	if err = server.Serve(l); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
