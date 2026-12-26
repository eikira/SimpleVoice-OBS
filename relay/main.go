// SimpleVoice OBS Relay: connects the VoiceStudio+SimpleVoice OBS Connector browser extension (Chrome, Firefox) to OBS and
// speaks with its own OmniVoice engine. See README.
//
// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later
// Free software: you can redistribute it and/or modify it under the terms of the GNU General
// Public License v3 or later. It comes with NO WARRANTY. See the LICENSE file.
// Inspired by Social Stream Ninja.
package main

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed worker.py
var workerPy []byte

const version = "1.3.5"

// minExtension is the oldest browser extension this version is made for; the panel tells the user to update an older one.
const minExtension = "0.3.5"

var logOut io.Writer = os.Stdout

func logf(format string, args ...interface{}) {
	fmt.Fprintf(logOut, "["+time.Now().Format("15:04:05")+"] "+format+"\n", args...)
}

type config struct {
	host, port                string
	engineDir, voices, engine string
	python, ffmpeg            string
	steps                     int
}

// activeCfg is what the running relay uses (set once at start; the network page shows it).
var activeCfg config

// appDir is the folder the program runs from (where settings.txt normally lives too).
func appDir() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Dir(exe)
	}
	return "."
}

// settings.txt lives next to the program (PORT=8787 / HOST=127.0.0.1). If that folder cannot be
// written (for example Program Files), the settings are kept in the user's config folder instead.
func settingsPaths() (primary, fallback string) {
	if exe, err := os.Executable(); err == nil {
		primary = filepath.Join(filepath.Dir(exe), "settings.txt")
	}
	if d, err := os.UserConfigDir(); err == nil {
		fallback = filepath.Join(d, "SimpleVoice OBS", "settings.txt")
	}
	return
}

func parseSettings(path string, into map[string]string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if i := strings.Index(line, "="); i > 0 {
			into[strings.ToUpper(strings.TrimSpace(line[:i]))] = strings.TrimSpace(line[i+1:])
		}
	}
}

func readSettings() map[string]string {
	out := map[string]string{}
	p, f := settingsPaths()
	parseSettings(p, out)
	parseSettings(f, out) // the config-folder file only exists if the program folder was read-only
	return out
}

var settingsMu sync.Mutex

// writeSetting changes one KEY=value line, keeping the comments around it.
func writeSetting(key, value string) error {
	settingsMu.Lock() // two changes at once must not overwrite each other
	defer settingsMu.Unlock()
	try := func(path string) error {
		if path == "" {
			return fmt.Errorf("no path")
		}
		var lines []string
		if data, err := os.ReadFile(path); err == nil {
			lines = strings.Split(strings.TrimRight(string(data), "\r\n"), "\n")
		}
		found := false
		for i, l := range lines {
			t := strings.TrimSpace(l)
			if !strings.HasPrefix(t, "#") && strings.HasPrefix(strings.ToUpper(t), key+"=") {
				lines[i] = key + "=" + value
				found = true
			}
		}
		if !found {
			lines = append(lines, key+"="+value)
		}
		os.MkdirAll(filepath.Dir(path), 0o755)
		return os.WriteFile(path, []byte(strings.Join(lines, "\r\n")+"\r\n"), 0o644)
	}
	p, f := settingsPaths()
	if err := try(p); err == nil {
		os.Remove(f) // so there is only one place that decides
		return nil
	}
	return try(f)
}

func validPort(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 1024 && n <= 65535
}

func loadConfig(flagHost, flagPort string) config {
	s := readSettings()
	pick := func(flagVal, env, key, def string) string {
		if flagVal != "" {
			return flagVal
		}
		if v := os.Getenv(env); v != "" {
			return v
		}
		if v := s[key]; v != "" {
			return v
		}
		return def
	}
	steps, _ := strconv.Atoi(pick("", "STEPS", "STEPS", "32"))
	if steps < 4 || steps > 64 {
		steps = 32
	}
	eng := pick("", "ENGINEDIR", "ENGINEDIR", appDir())
	py := pick("", "PYTHON", "PYTHON", defaultPython(eng))
	return config{host: pick(flagHost, "HOST", "HOST", "127.0.0.1"), port: pick(flagPort, "PORT", "PORT", "8787"),
		engineDir: eng, python: py, ffmpeg: pick("", "FFMPEG", "FFMPEG", ""), steps: steps, voices: pick("", "VOICES", "VOICES", defaultVoicesDir()), engine: strings.ToLower(pick("", "ENGINE", "ENGINE", "auto"))}
}

func printAddresses(cfg config) {
	fmt.Println("Addresses of this computer (adapters that are up):")
	list := listAdapters()
	if len(list) == 0 {
		fmt.Println("  none found")
	}
	for _, a := range list {
		tag := "private network"
		switch {
		case a.Kind == "shared":
			tag = "PROBABLY A VPN"
		case a.Kind == "public":
			tag = "NOT PRIVATE"
		case a.Virtual:
			tag = "LOOKS LIKE A VPN OR VIRTUAL ADAPTER"
		}
		fmt.Printf("  %-16s %-28s %s\n", a.Address, a.Adapter, tag)
	}
	fmt.Println("Choose your real home or office network, not a VPN. Save one with:  --set-host ADDRESS")
	fmt.Println("The extension reaches the relay at the address in its pairing code or Relay address (port now " + cfg.port + "): after a change, paste the new pairing code.")
}

// doStop asks a running relay (on this computer) to close. Returns the exit code.
func doStop(cfg config) int {
	req, _ := http.NewRequest(http.MethodPost, "http://"+dialHost(cfg)+":"+cfg.port+"/shutdown", nil)
	req.Header.Set("X-Relay-Stop", "1")
	c := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{Proxy: nil}}
	resp, err := c.Do(req)
	if err != nil {
		fmt.Println("The relay was not running.")
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		fmt.Println("Something else is using port " + cfg.port + " (not this relay).")
		return 2
	}
	// wait until it is really gone
	for i := 0; i < 30; i++ {
		time.Sleep(100 * time.Millisecond)
		if conn, err := net.DialTimeout("tcp", net.JoinHostPort(dialHost(cfg), cfg.port), 300*time.Millisecond); err != nil {
			break
		} else {
			conn.Close()
		}
	}
	fmt.Println("The relay has been stopped.")
	return 0
}

func main() {
	showVersion := flag.Bool("version", false, "print the version")
	stop := flag.Bool("stop", false, "stop a running relay")
	setPort := flag.String("set-port", "", "save a new port (1024-65535) to settings.txt")
	restarted := flag.Bool("restarted", false, "internal: started by the port-change restart")
	openFolder := flag.Bool("open-folder", false, "open the folder this program runs from")
	setHost := flag.String("set-host", "", "save the address to listen on (an address from --list-addresses, or 127.0.0.1)")
	yesPublic := flag.Bool("yes-not-private", false, "with --set-host: confirm an address that is not in a private range")
	listAddr := flag.Bool("list-addresses", false, "list the addresses of this computer with their adapters")
	openNet := flag.Bool("open-network", false, "open the page where the listening address is chosen")
	host := flag.String("host", "", "address to listen on (default 127.0.0.1)")
	openPanel := flag.Bool("open-panel", false, "open the control panel in the browser once running")
	port := flag.String("port", "", "port to listen on (default 8787)")
	flag.Parse()
	cfg := loadConfig(*host, *port)

	if *showVersion {
		fmt.Println("SimpleVoice OBS Relay Version " + version)
		fmt.Println("Free and open source software (GPL-3.0-or-later). Inspired by Social Stream Ninja.")
		return
	}
	if *setPort != "" {
		if !validPort(*setPort) {
			fmt.Println("The port must be a number from 1024 to 65535.")
			os.Exit(2)
		}
		if err := writeSetting("PORT", *setPort); err != nil {
			fmt.Println("Could not save the setting:", err)
			os.Exit(1)
		}
		fmt.Println("Port saved: " + *setPort + ". Restart the relay. Then paste the new pairing code into the extension settings (or set the new Relay address) and use the new OBS URL.")
		return
	}
	if *listAddr {
		printAddresses(cfg)
		return
	}
	if *setHost != "" {
		h := strings.TrimSpace(*setHost)
		if msg := checkHost(h, *yesPublic); msg != "" {
			fmt.Println(msg)
			os.Exit(2)
		}
		if err := writeSetting("HOST", h); err != nil {
			fmt.Println("Could not save the setting:", err)
			os.Exit(1)
		}
		fmt.Println("Listening address saved: " + h + ". Restart the relay.")
		if h != "127.0.0.1" {
			fmt.Println("Then set the Relay address in the extension (on the other PC) to http://" + h + ":" + cfg.port)
		}
		return
	}
	if *openNet {
		if err := openPath("http://" + dialHost(cfg) + ":" + cfg.port + "/network"); err != nil {
			fmt.Println("Could not open the browser. Open this address yourself: http://" + dialHost(cfg) + ":" + cfg.port + "/network")
			os.Exit(1)
		}
		return
	}
	if *stop {
		os.Exit(doStop(cfg))
	}
	if *openFolder {
		if err := openPath(appDir()); err != nil {
			fmt.Println("Could not open the folder:", err)
			fmt.Println("It is: " + appDir())
			os.Exit(1)
		}
		fmt.Println("Opened " + appDir())
		return
	}
	initLog()
	hostFallbackNote = resolveHost(&cfg)
	activeCfg = cfg
	if hostFallbackNote != "" {
		logf("%s", hostFallbackNote)
	}
	os.MkdirAll(cfg.voices, 0o755)
	script := filepath.Join(dataDir(), "worker.py")
	os.WriteFile(script, workerPy, 0o644)
	eng := newEngine(engineCfg{python: cfg.python, model: filepath.Join(cfg.engineDir, "models", "OmniVoice"), kokoro: filepath.Join(cfg.engineDir, "models", "kokoro"), script: script, asr: filepath.Join(cfg.engineDir, "models", "whisper-large-v3-turbo"), steps: cfg.steps, startWait: 5 * time.Minute})
	eng.setMode(cfg.engine)
	eng.setOptions(validLanguage(strings.ToLower(readSettings()["LANGUAGE"])), strings.EqualFold(readSettings()["NUMBERS"], "on"))
	r := newRelay(eng, voiceStore{dir: cfg.voices})
	r.ffmpeg = findFFmpeg(cfg.engineDir, cfg.ffmpeg)
	r.drafts = filepath.Join(dataDir(), "drafts")
	r.sounds = newSoundbites(filepath.Join(dataDir(), "soundbites"))
	mediaDir := readSettings()["MEDIADIR"]
	if mediaDir == "" || !filepath.IsAbs(mediaDir) {
		mediaDir = filepath.Join(dataDir(), "media")
	}
	r.media = newMediaMgr(r.ffmpeg, mediaDir, filepath.Join(dataDir(), "media-incoming"))
	r.alerts = newAlerts(filepath.Join(dataDir(), alertsFile), r.hub, r.media.exists)
	r.media.usedBy = r.alerts.usedBy
	r.media.renamed = r.alerts.renameMedia
	r.conns = newConnections(filepath.Join(dataDir(), "platform-keys.json"), func(e alertEvent) {
		if r.credits != nil {
			x := r.alerts.peekName(cleanEvent(e))
			r.credits.platformEvent(x.Platform, kindGroup(x.Kind), x.ID, x.Name, x.Amount, x.Currency)
		}
		if e.Kind == "follow" { // the other events are seen in the chat by the extension
			r.follows.add(e.Platform, cleanEvent(e).Name) // for the extension's shout-outs (follows.go)
			r.emojiSend(map[string]interface{}{"items": []emojiItem{cleanEmojiItem(emojiItem{Platform: e.Platform, User: e.Name, Kind: "follow"})}})
		}
		r.alerts.emit(e)
	})
	r.conns.startAll()
	r.chat = newChatStyles(chatStylePath())
	r.credits = newCredits(creditsPath())
	r.emoji = newEmojiStore(emojiPath())
	r.pairFile = filepath.Join(dataDir(), "pairing-secret.txt")
	r.backups = newBackupMgr(r, filepath.Join(dataDir(), "backup-work"))
	r.pairSecret() // made the first time, so the panel and the extension always find one
	eng.start()
	var ln net.Listener
	var err error
	for try := 0; try < 40; try++ { // after a port change the old copy needs a moment to let go
		ln, err = net.Listen("tcp", net.JoinHostPort(cfg.host, cfg.port))
		if err == nil || !*restarted {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err != nil {
		eng.stop() // the engine was started above; do not leave it running without a relay
		kind := portKind(cfg)
		if kind == relayKind { // started a second time (Start menu, shortcut): just show the panel
			openPath("http://" + dialHost(cfg) + ":" + cfg.port + "/")
			return
		}
		fatal(portBusyMessage(cfg, kind))
		os.Exit(1)
	}
	srv := &http.Server{Handler: r}
	go srv.Serve(ln)
	go firewallProbe(cfg.host) // lets a firewall ask about this program when it listens on a network address
	go func() {
		for {
			select {
			case <-time.After(15 * time.Second):
				r.hub.ping() // keeps OBS connections alive
			case <-r.quit:
				return
			}
		}
	}()
	if *openPanel {
		openPath("http://" + dialHost(cfg) + ":" + cfg.port + "/")
	}
	logf("SimpleVoice OBS Relay Version %s running on http://%s:%s", version, cfg.host, cfg.port)
	if !isLocalOnly(cfg.host) {
		logf("WARNING: listening beyond this PC (%s). Others on that network can have audio made without the secret, and see what your OBS page gets if they know your ID. Use only a network you trust.", cfg.host)
	}

	runUI(r, cfg) // blocks until the relay should close
	srv.Close()
	eng.stop()
	logf("Relay stopped.")
}

// defaultVoicesDir keeps voices next to the program (the install folder), where setup made it.
func defaultVoicesDir() string { return filepath.Join(appDir(), "voices") }

// portKind asks whatever answers on the port who it is: "simplevoice" (this program), "voicestudio" (the
// standalone VoiceStudio OBS Connector Relay, which uses the same port) or "" (something else).
func portKind(cfg config) string {
	c := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}}
	resp, err := c.Get("http://" + net.JoinHostPort(dialHost(cfg), cfg.port) + "/info")
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var m struct {
		Kind string `json:"kind"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&m) != nil {
		return ""
	}
	return m.Kind
}

// portBusyMessage says what is using the port.
func portBusyMessage(cfg config, kind string) string {
	if kind == "voicestudio" {
		return "The VoiceStudio OBS Connector Relay is already running and uses port " + cfg.port + ". Close it first (right-click its icon, then Stop relay and exit), then start SimpleVoice OBS."
	}
	return "Port " + cfg.port + " is already in use by another program. Change the port in settings.txt."
}

// defaultPython is the Python that setup installed in the engine folder.
func defaultPython(eng string) string {
	if runtime.GOOS != "windows" {
		return filepath.Join(eng, "runtime", "python", "bin", "python3")
	}
	return filepath.Join(eng, "runtime", "python", "python.exe")
}
