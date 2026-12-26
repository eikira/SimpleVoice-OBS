package main

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type collector struct {
	mu sync.Mutex
	ev []alertEvent
}

func (c *collector) add(e alertEvent) { c.mu.Lock(); c.ev = append(c.ev, e); c.mu.Unlock() }
func (c *collector) get() []alertEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]alertEvent(nil), c.ev...)
}
func (c *collector) wait(t *testing.T, n int) []alertEvent {
	t.Helper()
	for i := 0; i < 400; i++ {
		if g := c.get(); len(g) >= n {
			return g
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected %d events, got %v", n, c.get())
	return nil
}

func testConns(t *testing.T) (*connections, *collector) {
	col := &collector{}
	c := newConnections(filepath.Join(t.TempDir(), "keys.json"), col.add)
	c.sleep = func(ctx context.Context, d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(5 * time.Millisecond):
			return true
		}
	}
	t.Cleanup(c.close)
	return c, col
}

func TestRumbleConnector(t *testing.T) {
	var mu sync.Mutex
	round := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("key") != "SECRETKEY123" {
			w.WriteHeader(401)
			return
		}
		mu.Lock()
		round++
		n := round
		mu.Unlock()
		a := `{"username":"Owner","gifted_subs":{"recent_gifted_subs":[{"purchased_by":"oldgift","total_gifts":1,"remaining_gifts":1,"gift_type":"rumble","video_id":1}]},"followers":{"recent_followers":[{"username":"old","followed_on":"t0"}]},"subscribers":{"recent_subscribers":[{"username":"subA","amount_cents":500,"subscribed_on":"t0"}]},"livestreams":[{"stream_key":"NEVER","chat":{"recent_rants":[]}}]}`
		if n >= 3 {
			a = `{"username":"Owner","gifted_subs":{"recent_gifted_subs":[{"purchased_by":"Santa","total_gifts":5,"remaining_gifts":5,"gift_type":"rumble","video_id":2},{"purchased_by":"oldgift","total_gifts":1,"remaining_gifts":0,"gift_type":"rumble","video_id":1}]},"followers":{"recent_followers":[{"username":"newf","followed_on":"t1"},{"username":"old","followed_on":"t0"}]},"subscribers":{"recent_subscribers":[{"username":"subB","amount_cents":1000,"subscribed_on":"t1"},{"username":"subA","amount_cents":500,"subscribed_on":"t0"}]},"livestreams":[{"chat":{"recent_rants":[{"username":"rich","text":"hi","created_on":"t2","amount_cents":2500}]}}]}`
		}
		w.Write([]byte(a))
	}))
	defer srv.Close()
	c, col := testConns(t)
	c.ep.RumbleAPI = srv.URL
	if err := c.connectRumble(context.Background(), "https://x/?key=WRONGKEY99"); err == nil || strings.Contains(err.Error(), "WRONGKEY99") {
		t.Fatalf("wrong key must fail without echoing it: %v", err)
	}
	if err := c.connectRumble(context.Background(), "https://rumble.com/-livestream-api/get-data?key=SECRETKEY123"); err != nil {
		t.Fatal(err)
	}
	ev := col.wait(t, 4)
	kinds := map[string]alertEvent{}
	for _, e := range ev {
		kinds[e.Kind] = e
		if e.Platform != "rumble" {
			t.Fatal("platform")
		}
	}
	if kinds["follow"].Name != "newf" || kinds["sub"].Name != "subB" || kinds["sub"].Amount != 10 || kinds["tip"].Amount != 25 || kinds["gift"].Name != "Santa" || kinds["gift"].Amount != 5 {
		t.Fatalf("events: %+v", ev)
	}
	time.Sleep(60 * time.Millisecond)
	if len(col.get()) != 4 {
		t.Fatalf("no repeats expected: %+v", col.get())
	}
	known, sub, owner := c.rumbleRole(context.Background(), "@SubB")
	if !known || !sub || owner {
		t.Fatal("role subscriber")
	}
	if _, _, o := c.rumbleRole(context.Background(), "owner"); !o {
		t.Fatal("owner")
	}
	if _, s, _ := c.rumbleRole(context.Background(), "nobody"); s {
		t.Fatal("nobody")
	}
	b, _ := os.ReadFile(c.path)
	if !strings.Contains(string(b), "SECRETKEY123") || strings.Contains(string(b), "NEVER") {
		t.Fatal("key file")
	}
	if fi, _ := os.Stat(c.path); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatal("mode")
	}
	if k := cleanRumbleKey("a b"); k != "" {
		t.Fatal("space key")
	}
}

func TestYouTubeConnector(t *testing.T) {
	var mu sync.Mutex
	polls := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/device/code", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("client_secret") == "" {
			w.WriteHeader(400)
			return
		}
		w.Write([]byte(`{"device_code":"dc","user_code":"ABCD-EFGH","verification_url":"https://google.example/device","expires_in":300,"interval":2}`))
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"access_token":"AT","refresh_token":"RT","expires_in":3600}`))
	})
	mux.HandleFunc("/yt/liveBroadcasts", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer AT" {
			w.WriteHeader(401)
			return
		}
		// as YouTube: exactly one filter parameter, else 400 incompatibleParameters
		filters := 0
		for _, f := range []string{"broadcastStatus", "id", "mine"} {
			if r.URL.Query().Has(f) {
				filters++
			}
		}
		if filters != 1 {
			w.WriteHeader(400)
			w.Write([]byte(`{"error":{"code":400,"errors":[{"reason":"incompatibleParameters"}]}}`))
			return
		}
		w.Write([]byte(`{"items":[{"snippet":{"liveChatId":"CHAT1"}}]}`))
	})
	mux.HandleFunc("/yt/liveChat/messages", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		polls++
		n := polls
		mu.Unlock()
		old := `{"id":"m0","snippet":{"type":"superChatEvent","superChatDetails":{"amountMicros":"1000000","currency":"USD"}},"authorDetails":{"displayName":"early"}}`
		if n == 1 {
			w.Write([]byte(`{"nextPageToken":"p2","pollingIntervalMillis":1,"items":[` + old + `]}`))
			return
		}
		w.Write([]byte(`{"nextPageToken":"p3","pollingIntervalMillis":1,"items":[` + old + `,{"id":"m1","snippet":{"type":"superChatEvent","superChatDetails":{"amountMicros":"5000000","currency":"EUR","userComment":"yo"}},"authorDetails":{"displayName":"fan"}},{"id":"m2","snippet":{"type":"newSponsorEvent"},"authorDetails":{"displayName":"mem"}},{"id":"m3","snippet":{"type":"textMessageEvent"},"authorDetails":{"displayName":"x"}}]}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c, col := testConns(t)
	c.ep.GoogleAuth, c.ep.GoogleAPI = srv.URL, srv.URL+"/yt"
	if _, err := c.startYouTube(context.Background(), "bad", "bad"); err == nil {
		t.Fatal("bad ids accepted")
	}
	f, err := c.startYouTube(context.Background(), "1234567890-abcdefghij.apps.googleusercontent.com", "GOCSPX-secretsecret")
	if err != nil || f.userCode != "ABCD-EFGH" {
		t.Fatalf("%v %+v", err, f)
	}
	ev := col.wait(t, 2)
	if ev[0].Name != "fan" || ev[0].Amount != 5 || ev[0].Currency != "EUR" || ev[0].Message != "yo" || ev[1].Kind != "sub" {
		t.Fatalf("%+v", ev)
	}
	for _, e := range ev {
		if e.ID == "m0" {
			t.Fatal("baseline message announced")
		}
	}
}

func wsServerAccept(t *testing.T, w http.ResponseWriter, r *http.Request) (send func(string), done func()) {
	sum := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + wsGUID))
	hj := w.(http.Hijacker)
	conn, rw, _ := hj.Hijack()
	rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + base64.StdEncoding.EncodeToString(sum[:]) + "\r\n\r\n")
	rw.Flush()
	send = func(s string) {
		b := []byte(s)
		hdr := []byte{0x81}
		if len(b) < 126 {
			hdr = append(hdr, byte(len(b)))
		} else {
			hdr = append(hdr, 126, byte(len(b)>>8), byte(len(b)))
		}
		conn.Write(append(hdr, b...))
	}
	return send, func() { conn.Close() }
}

func TestTwitchConnector(t *testing.T) {
	var subs sync.Map
	mux := http.NewServeMux()
	mux.HandleFunc("/id/device", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"device_code":"dc","user_code":"WXYZ","verification_uri":"https://twitch.example/activate","expires_in":300,"interval":2}`))
	})
	mux.HandleFunc("/id/token", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"access_token":"AT","refresh_token":"RT","expires_in":3600}`))
	})
	mux.HandleFunc("/id/validate", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"user_id":"42","login":"streamer"}`))
	})
	mux.HandleFunc("/api/eventsub/subscriptions", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Type string }
		json.NewDecoder(r.Body).Decode(&b)
		subs.Store(b.Type, r.Header.Get("Client-Id"))
		w.WriteHeader(202)
	})
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		send, done := wsServerAccept(t, w, r)
		defer done()
		send(`{"metadata":{"message_id":"w1","message_type":"session_welcome"},"payload":{"session":{"id":"S1","keepalive_timeout_seconds":10}}}`)
		time.Sleep(150 * time.Millisecond)
		n := func(id, typ, ev string) {
			send(fmt.Sprintf(`{"metadata":{"message_id":%q,"message_type":"notification","subscription_type":%q},"payload":{"event":%s}}`, id, typ, ev))
		}
		n("n1", "channel.follow", `{"user_name":"fol"}`)
		n("n1", "channel.follow", `{"user_name":"fol"}`)
		n("n2", "channel.subscribe", `{"user_name":"gifted","is_gift":true}`)
		n("n3", "channel.subscribe", `{"user_name":"sub"}`)
		n("n4", "channel.cheer", `{"user_name":"cheerer","bits":300,"message":"go"}`)
		n("n5", "channel.raid", `{"from_broadcaster_user_name":"raider","viewers":77}`)
		n("n6", "channel.subscription.gift", `{"user_name":"giver","total":5}`)
		time.Sleep(300 * time.Millisecond)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c, col := testConns(t)
	c.ep.TwitchID, c.ep.TwitchAPI, c.ep.TwitchWS = srv.URL+"/id", srv.URL+"/api", "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws"
	if _, err := c.startTwitch(context.Background(), "not a client id"); err == nil {
		t.Fatal("bad id")
	}
	if _, err := c.startTwitch(context.Background(), "abcdefghijklmnopqrstuvwxyz1234"); err != nil {
		t.Fatal(err)
	}
	ev := col.wait(t, 5)
	want := []string{"follow:fol", "sub:sub", "tip:cheerer", "raid:raider", "gift:giver"}
	for i, e := range ev[:5] {
		if e.Kind+":"+e.Name != want[i] {
			t.Fatalf("event %d: %+v", i, ev)
		}
	}
	if ev[2].Amount != 300 || ev[3].Amount != 77 || ev[4].Amount != 5 {
		t.Fatalf("%+v", ev)
	}
	cnt := 0
	subs.Range(func(k, v interface{}) bool { cnt++; return true })
	if cnt != 6 {
		t.Fatalf("subscriptions: %d", cnt)
	}
	if c.states()["twitch"].State != "ok" {
		t.Fatalf("%+v", c.states())
	}
}

func TestKickWebhook(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	pemKey := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]string{"public_key": pemKey}})
	}))
	defer api.Close()
	c, col := testConns(t)
	c.ep.KickAPI = api.URL
	post := func(id, typ, body string, sign bool, ts time.Time) int {
		req := httptest.NewRequest("POST", "/kick/webhook", strings.NewReader(body))
		tss := ts.UTC().Format(time.RFC3339)
		h := sha256.Sum256([]byte(id + "." + tss + "." + body))
		sig, _ := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, h[:])
		if !sign {
			sig[0] ^= 1
		}
		req.Header.Set("Kick-Event-Message-Id", id)
		req.Header.Set("Kick-Event-Message-Timestamp", tss)
		req.Header.Set("Kick-Event-Type", typ)
		req.Header.Set("Kick-Event-Signature", base64.StdEncoding.EncodeToString(sig))
		rec := httptest.NewRecorder()
		c.webhook(rec, req)
		return rec.Code
	}
	now := time.Now()
	if post("a", "channel.followed", `{"follower":{"username":"kf"}}`, true, now) != 200 {
		t.Fatal("valid refused")
	}
	if post("a", "channel.followed", `{"follower":{"username":"kf"}}`, true, now) != 200 {
		t.Fatal("repeat")
	}
	if post("b", "channel.followed", `{"follower":{"username":"evil"}}`, false, now) != 400 {
		t.Fatal("bad signature accepted")
	}
	if post("c", "channel.followed", `{"follower":{"username":"old"}}`, true, now.Add(-time.Hour)) != 400 {
		t.Fatal("old accepted")
	}
	if post("d", "kicks.gifted", `{"sender":{"username":"k"},"gift":{"amount":100,"message":"m"}}`, true, now) != 200 {
		t.Fatal("kicks")
	}
	ev := col.wait(t, 2)
	time.Sleep(30 * time.Millisecond)
	ev = col.get()
	if len(ev) != 2 || ev[0].Name != "kf" || ev[1].Kind != "tip" || ev[1].Amount != 100 {
		t.Fatalf("%+v", ev)
	}
	rec := httptest.NewRecorder()
	c.webhook(rec, httptest.NewRequest("GET", "/kick/webhook", nil))
	if rec.Code != 405 {
		t.Fatal("GET")
	}
}

func TestPlatformHTTPAndRoles(t *testing.T) {
	isolate(t)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"username":"Owner","subscribers":{"recent_subscribers":[{"username":"SubX"}]}}`))
	}))
	defer api.Close()
	r := alertRelay(t)
	r.conns, _ = testConns(t)
	r.conns.ep.RumbleAPI = api.URL
	secret := r.pairSecret()
	if err := r.conns.connectRumble(context.Background(), "ABCDEFGH12345"); err != nil {
		t.Fatal(err)
	}
	do := func(body string, signed bool) (int, map[string]interface{}) {
		auth := ""
		if signed {
			auth, _ = signHeader(secret, "POST", "/v1/roles/check", []byte(body), time.Now())
		}
		return callRelay(r, otherPC, "POST", "/v1/roles/check", auth, []byte(body))
	}
	if code, _ := do(`{"platform":"rumble","user":"subx"}`, false); code != 401 {
		t.Fatalf("unsigned: %d", code)
	}
	code, m := do(`{"platform":"rumble","user":"subx"}`, true)
	if code != 200 || m["known"] != true || m["subscriber"] != true || m["owner"] != false {
		t.Fatalf("%d %v", code, m)
	}
	if _, m = do(`{"platform":"youtube","user":"subx"}`, true); m["known"] != false {
		t.Fatalf("other platform: %v", m)
	}
	// the key never comes back through the panel state
	req := httptest.NewRequest("GET", "http://127.0.0.1:8787/api/platform", nil)
	req.RemoteAddr = "127.0.0.1:5000"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 || strings.Contains(w.Body.String(), "ABCDEFGH12345") {
		t.Fatalf("panel: %d %s", w.Code, w.Body.String())
	}
	// changes need the panel header
	req = httptest.NewRequest("POST", "http://127.0.0.1:8787/api/platform/disconnect", strings.NewReader(`{"platform":"rumble"}`))
	req.RemoteAddr = "127.0.0.1:5000"
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code == 200 {
		t.Fatal("disconnect without header")
	}
	req.Header.Set("X-Relay-Panel", "1")
	req.Body = nopCloser(strings.NewReader(`{"platform":"rumble"}`))
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 || r.conns.exportKeys() != nil {
		t.Fatalf("disconnect: %d", w.Code)
	}
	// the backup carries the keys and takes them back
	r.conns.keys.Twitch = twitchKeys{ClientID: "c", Refresh: "RR"}
	data := r.conns.exportKeys()
	r.conns.keys = platformKeys{}
	if err := r.conns.importKeys(data); err != nil || r.conns.keys.Twitch.Refresh != "RR" {
		t.Fatalf("import: %v", err)
	}
	if err := r.conns.importKeys([]byte("nonsense")); err == nil {
		t.Fatal("bad import")
	}
}

func nopCloser(r *strings.Reader) *readCloser { return &readCloser{r} }

type readCloser struct{ *strings.Reader }

func (readCloser) Close() error { return nil }

func TestRoleChecksOfTheOtherPlatforms(t *testing.T) {
	var calls int
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		switch r.URL.Path {
		case "/api/users":
			if r.Header.Get("Authorization") != "Bearer tok" || r.Header.Get("Client-Id") != "cid" {
				w.WriteHeader(401)
				return
			}
			switch r.URL.Query().Get("login") {
			case "subby":
				w.Write([]byte(`{"data":[{"id":"11"}]}`))
			case "plain":
				w.Write([]byte(`{"data":[{"id":"12"}]}`))
			default:
				w.Write([]byte(`{"data":[]}`))
			}
		case "/api/subscriptions":
			if r.URL.Query().Get("broadcaster_id") != "99" {
				w.WriteHeader(400)
				return
			}
			if r.URL.Query().Get("user_id") == "11" {
				w.Write([]byte(`{"data":[{"user_id":"11"}]}`))
				return
			}
			w.WriteHeader(404)
			w.Write([]byte(`{"status":404}`))
		case "/yt/channels":
			if r.Header.Get("Authorization") != "Bearer ytok" {
				w.WriteHeader(401)
				return
			}
			w.Write([]byte(`{"items":[{"snippet":{"title":"Big Channel"}}]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c, _ := testConns(t)
	c.ep.TwitchAPI, c.ep.GoogleAPI = srv.URL+"/api", srv.URL+"/yt"
	far := c.now().Unix() + 3600
	c.keys.Twitch = twitchKeys{ClientID: "cid", Access: "tok", Refresh: "r", Expires: far, UserID: "99", Login: "Boss"}
	c.keys.YouTube = ytKeys{Access: "ytok", Refresh: "r", Expires: far}
	c.keys.Kick = kickKeys{Login: "KickBoss"}
	ctx := context.Background()

	if k, s, o := c.roleOf(ctx, "twitch", "@Subby"); !k || !s || o {
		t.Fatalf("twitch subscriber: %v %v %v", k, s, o)
	}
	if k, s, o := c.roleOf(ctx, "twitch", "plain"); !k || s || o {
		t.Fatalf("twitch not subscribed: %v %v %v", k, s, o)
	}
	if k, s, o := c.roleOf(ctx, "twitch", "nobody-here"); !k || s || o {
		t.Fatalf("twitch unknown name: %v %v %v", k, s, o)
	}
	if _, _, o := c.roleOf(ctx, "twitch", "boss"); !o {
		t.Fatal("twitch owner is the account that logged in")
	}
	mu.Lock()
	before := calls
	mu.Unlock()
	c.roleOf(ctx, "twitch", "subby")
	mu.Lock()
	if calls != before {
		t.Fatal("a second question about the same name must come from the memory")
	}
	mu.Unlock()
	if k, _, o := c.roleOf(ctx, "youtube", "big channel"); !k || !o {
		t.Fatalf("youtube owner: %v %v", k, o)
	}
	if k, s, o := c.roleOf(ctx, "youtube", "someone"); !k || s || o {
		t.Fatalf("youtube other: %v %v %v", k, s, o)
	}
	if _, _, o := c.roleOf(ctx, "kick", "kickboss"); !o {
		t.Fatal("kick owner")
	}
	if k, _, _ := c.roleOf(ctx, "kick", "someone"); !k {
		t.Fatal("kick is connected, so it can say who is not the owner")
	}
	d, _ := testConns(t)
	for _, p := range []string{"twitch", "youtube", "kick", "rumble", "other"} {
		if k, _, _ := d.roleOf(ctx, p, "x"); k {
			t.Fatalf("%s is not connected, so nothing is known", p)
		}
	}
}

// Gifted subscriptions: announced once, also when remaining_gifts falls later; a time field of any "_on"/"_at" name
// makes two otherwise equal purchases different events.
func TestRumbleGiftedSubs(t *testing.T) {
	parse := func(s string) *rumbleAnswer {
		var a rumbleAnswer
		if err := json.Unmarshal([]byte(s), &a); err != nil {
			t.Fatal(err)
		}
		return &a
	}
	var seen seenSet
	start := parse(`{"gifted_subs":{"num_gifted_subs":1,"recent_gifted_subs":[{"total_gifts":2,"gift_type":"rumble","remaining_gifts":2,"video_id":"7","purchased_by":"Ann"}]}}`)
	if ev := rumbleEvents(start, &seen, true); len(ev) != 0 {
		t.Fatalf("the first answer is only the starting point: %+v", ev)
	}
	claimed := parse(`{"gifted_subs":{"recent_gifted_subs":[{"total_gifts":2,"gift_type":"rumble","remaining_gifts":1,"video_id":7,"purchased_by":"Ann"}]}}`)
	if ev := rumbleEvents(claimed, &seen, false); len(ev) != 0 {
		t.Fatalf("a falling remaining_gifts (and video_id as a number) must not announce the purchase again: %+v", ev)
	}
	next := parse(`{"gifted_subs":{"recent_gifted_subs":[{"total_gifts":3,"gift_type":"rumble","remaining_gifts":3,"video_id":7,"purchased_by":"Bob","gifted_on":"t5"},{"total_gifts":2,"gift_type":"rumble","remaining_gifts":1,"video_id":7,"purchased_by":"Ann"}]}}`)
	ev := rumbleEvents(next, &seen, false)
	if len(ev) != 1 || ev[0].Kind != "gift" || ev[0].Name != "Bob" || ev[0].Amount != 3 || ev[0].Platform != "rumble" {
		t.Fatalf("one new gift expected: %+v", ev)
	}
	again := parse(`{"gifted_subs":{"recent_gifted_subs":[{"total_gifts":3,"gift_type":"rumble","remaining_gifts":3,"video_id":7,"purchased_by":"Bob","gifted_on":"t6"}]}}`)
	if ev := rumbleEvents(again, &seen, false); len(ev) != 1 {
		t.Fatalf("the same buyer and counts with a new time is a new gift: %+v", ev)
	}
}

func TestYouTubeOwnKinds(t *testing.T) {
	sticker := ytMessage{ID: "s1"}
	sticker.Snippet.Type, sticker.Snippet.Sticker.Micros, sticker.Snippet.Sticker.Cur = "superStickerEvent", "2000000", "USD"
	if e, ok := ytEvent(sticker); !ok || e.Kind != "sticker" || e.Amount != 2 || e.Currency != "USD" || !validAlertKind("youtube", e.Kind) {
		t.Fatalf("sticker: %+v", e)
	}
	ms := ytMessage{ID: "m1"}
	ms.Snippet.Type, ms.Snippet.Milestone.Months, ms.Snippet.Milestone.Comment = "memberMilestoneChatEvent", 6, "still here"
	if e, ok := ytEvent(ms); !ok || e.Kind != "milestone" || e.Amount != 6 || e.Message != "still here" || !validAlertKind("youtube", e.Kind) {
		t.Fatalf("milestone: %+v", e)
	}
	if formatAmount(alertEvent{Kind: "sticker", Amount: 2, Currency: "USD"}) != "2 USD" || kindGroup("sticker") != "tip" || kindGroup("milestone") != "sub" || kindGroup("gift") != "gift" {
		t.Fatal("amount text or credits group")
	}
	if eventLabel("youtube", "follow") != "New subscriber" || eventLabel("youtube", "milestone") != "Member milestone" {
		t.Fatal("labels")
	}
}

func TestYouTubeNewSubscribers(t *testing.T) {
	var mu sync.Mutex
	looks := 0
	lists := [][]string{{"A"}, {"B", "A"}, {"C", "B", "A"}}
	mux := http.NewServeMux()
	mux.HandleFunc("/device/code", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"device_code":"dc","user_code":"ABCD-EFGH","verification_url":"https://google.example/device","expires_in":300,"interval":1}`))
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"access_token":"AT","refresh_token":"RT","expires_in":3600}`))
	})
	mux.HandleFunc("/yt/liveBroadcasts", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"items":[]}`)) })
	mux.HandleFunc("/yt/subscriptions", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("myRecentSubscribers") != "true" || r.URL.Query().Get("part") != "subscriberSnippet" {
			w.WriteHeader(400)
			return
		}
		mu.Lock()
		l := lists[minInt(looks, len(lists)-1)]
		looks++
		mu.Unlock()
		var items []string
		for _, n := range l {
			items = append(items, `{"subscriberSnippet":{"channelId":"UC`+n+`","title":"Fan `+n+`"}}`)
		}
		w.Write([]byte(`{"items":[` + strings.Join(items, ",") + `]}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c, col := testConns(t)
	c.ep.GoogleAuth, c.ep.GoogleAPI = srv.URL, srv.URL+"/yt"
	var clock int64
	start := time.Now()
	c.now = func() time.Time { return start.Add(time.Duration(atomic.AddInt64(&clock, 1)) * 2 * time.Minute) } // a minute has always passed
	if _, err := c.startYouTube(context.Background(), "1234567890-abcdefghij.apps.googleusercontent.com", "GOCSPX-secretsecret"); err != nil {
		t.Fatal(err)
	}
	ev := col.wait(t, 2)
	if ev[0].Kind != "follow" || ev[0].Name != "Fan B" || ev[1].Name != "Fan C" || ev[0].ID != "ytsub-UCB" {
		t.Fatalf("%+v", ev)
	}
}
