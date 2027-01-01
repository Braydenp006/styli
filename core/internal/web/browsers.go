package web

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"styli/core/internal/activity"
	"sync"
	"time"

	"rsc.io/qr"

	"styli/core/internal/browsers"
)

// sessionCookie carries a trusted browser's session secret. HttpOnly keeps it
// from the page's scripts, SameSite=Strict from requests other sites start.
// Over HTTPS it is __Host-styli_session and Secure: never sent without TLS,
// and only to this exact host. Plain http is loopback only, where neither can
// be set.
const sessionCookie = "styli_session"

func cookieName(r *http.Request) string {
	if r.TLS != nil {
		return "__Host-" + sessionCookie
	}
	return sessionCookie
}

// Failed joins (an unknown, used or expired link) and wrong passwords allowed
// per minute, from anyone, before both are refused for a while. A link is 256
// random bits, and a password works only with a trusted browser's cookie, so
// this is a second wall, not the first.
const (
	joinFailLimit  = 10
	joinFailWindow = time.Minute
)

// timeNow is the join limit's clock; tests move it.
var timeNow = time.Now

// noSession is the API calls a browser makes before it is signed in.
var noSession = map[string]bool{"POST /api/join": true, "GET /api/signin": true, "POST /api/signin": true}

type browserKey struct{}

// thisBrowser is the ID of the browser making the request ("" when the server
// keeps no browser list, as on a device).
func thisBrowser(r *http.Request) string {
	id, _ := r.Context().Value(browserKey{}).(string)
	return id
}

// auth lets a request into the API only from a signed-in browser, when this
// server keeps a browser list (the atrium). The page and its static files are
// open: they hold no notes, and the page shows how to sign in. Joining and
// signing back in with the password are the API calls that need no session.
func (s *server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The window needs no sign-in: nothing but the window can reach its handler (see Deps.Window).
		if s.Browsers == nil || s.Window != "" || !strings.HasPrefix(r.URL.Path, "/api/") || noSession[r.Method+" "+r.URL.Path] {
			next.ServeHTTP(w, r)
			return
		}
		secret := cookieSecret(r)
		b, renewed, ok := s.Browsers.Check(secret)
		if !ok {
			fail(w, http.StatusUnauthorized, "login_required", "This browser isn't signed in to your atrium.")
			return
		}
		if renewed {
			setSession(w, r, secret)
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), browserKey{}, b.ID)))
	})
}

func setSession(w http.ResponseWriter, r *http.Request, secret string) {
	http.SetCookie(w, &http.Cookie{Name: cookieName(r), Value: secret, Path: "/", MaxAge: int(browsers.KnownLife.Seconds()),
		HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
}

func clearSession(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookieName(r), Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
}

// joinLimit counts failed joins, sign-ins and password changes in the last joinFailWindow. By default the count is
// shared by everyone. With SignInPerAddress on, each network address has its own count of joinFailLimit, and the
// shared one only stops a flood from many addresses (joinFailShared).
type joinLimit struct {
	mu     sync.Mutex
	fails  []time.Time
	byAddr map[string][]time.Time
}

// joinFailShared is the shared count while each address has its own.
const joinFailShared = 100

// joinAddrsKept bounds the addresses remembered; past it the oldest counts are dropped.
const joinAddrsKept = 4096

func recent(ts []time.Time, now time.Time) []time.Time {
	kept := ts[:0]
	for _, t := range ts {
		if now.Sub(t) < joinFailWindow {
			kept = append(kept, t)
		}
	}
	return kept
}

// blocked says whether a try from addr is refused now. addr is "" when counts are shared.
func (l *joinLimit) blocked(now time.Time, addr string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.fails = recent(l.fails, now)
	if addr == "" {
		return len(l.fails) >= joinFailLimit
	}
	mine := recent(l.byAddr[addr], now)
	if len(mine) == 0 {
		delete(l.byAddr, addr)
	} else {
		l.byAddr[addr] = mine
	}
	return len(mine) >= joinFailLimit || len(l.fails) >= joinFailShared
}

func (l *joinLimit) fail(now time.Time, addr string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.fails = append(l.fails, now)
	if addr == "" {
		return
	}
	if l.byAddr == nil {
		l.byAddr = map[string][]time.Time{}
	}
	if _, ok := l.byAddr[addr]; !ok && len(l.byAddr) >= joinAddrsKept {
		for a, ts := range l.byAddr {
			if ts = recent(ts, now); len(ts) == 0 {
				delete(l.byAddr, a)
			}
		}
		if len(l.byAddr) >= joinAddrsKept {
			clear(l.byAddr) // a flood from many addresses: the shared count still holds
		}
	}
	l.byAddr[addr] = append(l.byAddr[addr], now)
}

// limitAddr is the address a try is counted under: "" (shared) unless SignInPerAddress is on. An IPv6 address counts
// by its /64, which one home or host usually holds whole.
func (s *server) limitAddr(r *http.Request) string {
	if s.Settings == nil || !s.Settings.Hub().SignInPerAddress {
		return ""
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	ip = ip.Unmap()
	if ip.Is6() {
		p, _ := ip.Prefix(64)
		return p.String()
	}
	return ip.String()
}

// tooMany refuses a try from r if its count is used up; it answers and returns true then.
func (s *server) tooMany(w http.ResponseWriter, r *http.Request, now time.Time, msg string) bool {
	if s.joins.blocked(now, s.limitAddr(r)) {
		fail(w, http.StatusTooManyRequests, "too_many_attempts", msg)
		return true
	}
	return false
}

type browserDTO struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	AddedAt  time.Time `json:"added_at"`
	LastSeen time.Time `json:"last_seen"`
	This     bool      `json:"this"` // the browser asking
}

func (s *server) browserList(r *http.Request) []browserDTO {
	me := thisBrowser(r)
	out := []browserDTO{}
	for _, b := range s.Browsers.List() {
		out = append(out, browserDTO{b.ID, b.Name, b.AddedAt, b.LastSeen, b.ID == me})
	}
	return out
}

// notAtrium answers for the browser endpoints on a device, which keeps no
// browser list (its page is for this machine only).
func (s *server) notAtrium(w http.ResponseWriter) bool {
	if s.Browsers != nil {
		return false
	}
	fail(w, http.StatusNotFound, "not_atrium", "Only the atrium signs browsers in.")
	return true
}

// getSession says which browser this is; the page asks first, and shows the
// sign-in screen on 401.
func (s *server) getSession(w http.ResponseWriter, r *http.Request) {
	if s.notAtrium(w) {
		return
	}
	if s.Window != "" { // the atrium's own window, which is no browser and is never signed out
		writeJSON(w, http.StatusOK, map[string]any{"window": true, "password_set": s.Browsers.HasPassword()})
		return
	}
	for _, b := range s.browserList(r) {
		if b.This {
			writeJSON(w, http.StatusOK, map[string]any{"browser": b, "password_set": s.Browsers.HasPassword()})
			return
		}
	}
	fail(w, http.StatusUnauthorized, "login_required", "This browser isn't signed in to your atrium.")
}

// join trusts a new browser through a one-time link and signs it in.
func (s *server) join(w http.ResponseWriter, r *http.Request) {
	if s.notAtrium(w) {
		return
	}
	var req struct {
		Token string `json:"token"`
		Name  string `json:"name"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	now := timeNow()
	if s.tooMany(w, r, now, "Too many links that didn't work. Wait a minute, then try again.") {
		return
	}
	b, secret, err := s.Browsers.Redeem(req.Token, req.Name)
	switch {
	case errors.Is(err, browsers.ErrBadLink):
		s.joins.fail(now, s.limitAddr(r))
		fail(w, http.StatusBadRequest, "bad_link", "This link has expired or was already used. Make a new one on a browser that's signed in: Settings, Browsers, Add a browser.")
		return
	case errors.Is(err, browsers.ErrBadName):
		fail(w, http.StatusBadRequest, "invalid", "Give this browser a name of up to 60 characters.")
		return
	case err != nil:
		s.failErr(w, err)
		return
	}
	s.Logf("web: a new browser was signed in: %q", b.Name)
	s.Activity.Add(activity.Browser, "A new browser, “"+b.Name+"”, was signed in.")
	setSession(w, r, secret)
	writeJSON(w, http.StatusCreated, map[string]any{"browser": browserDTO{b.ID, b.Name, b.AddedAt, b.LastSeen, true}})
}

// cookieSecret is the browser's cookie value, "" if it has none.
func cookieSecret(r *http.Request) string {
	if c, err := r.Cookie(cookieName(r)); err == nil {
		return c.Value
	}
	return ""
}

// signinOptions tells the signed-out page whether this browser can sign back
// in with the password: it is still trusted and the atrium has one.
func (s *server) signinOptions(w http.ResponseWriter, r *http.Request) {
	if s.notAtrium(w) {
		return
	}
	_, known := s.Browsers.Known(cookieSecret(r))
	writeJSON(w, http.StatusOK, map[string]any{"password": known && s.Browsers.HasPassword()})
}

// signin signs a trusted browser back in with the atrium's password.
func (s *server) signin(w http.ResponseWriter, r *http.Request) {
	if s.notAtrium(w) {
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	now := timeNow()
	if s.tooMany(w, r, now, "Too many tries that didn't work. Wait a minute, then try again.") {
		return
	}
	b, secret, err := s.Browsers.SignIn(cookieSecret(r), req.Password)
	if s.passwordErr(w, r, err, now) {
		return
	}
	s.Logf("web: %q signed in with the password", b.Name)
	s.Activity.Add(activity.Browser, "“"+b.Name+"” signed in with the password.")
	setSession(w, r, secret)
	writeJSON(w, http.StatusOK, map[string]any{"browser": browserDTO{b.ID, b.Name, b.AddedAt, b.LastSeen, true}})
}

// passwordErr answers for a failed password step; false if err is nil.
func (s *server) passwordErr(w http.ResponseWriter, r *http.Request, err error, now time.Time) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, browsers.ErrBadPassword):
		s.joins.fail(now, s.limitAddr(r))
		fail(w, http.StatusBadRequest, "wrong_password", "That password isn't right.")
	case errors.Is(err, browsers.ErrLocked):
		fail(w, http.StatusTooManyRequests, "locked", fmt.Sprintf("Too many wrong passwords on this browser. Wait %d minutes, or sign in with a link from a browser that's signed in.", int(browsers.LockFor.Minutes())))
	case errors.Is(err, browsers.ErrWeakPassword):
		fail(w, http.StatusBadRequest, "invalid", "Use a password of 8 to 256 characters.")
	default:
		s.failErr(w, err)
	}
	return true
}

// signout ends this browser's session. With a password set the browser stays
// trusted and keeps its cookie (sent again with its renewed life), to sign
// back in with the password; without one it is removed.
func (s *server) signout(w http.ResponseWriter, r *http.Request) {
	if s.notAtrium(w) {
		return
	}
	kept, err := s.Browsers.SignOut(thisBrowser(r))
	if err != nil {
		s.failErr(w, err)
		return
	}
	if kept {
		setSession(w, r, cookieSecret(r))
	} else {
		clearSession(w, r)
	}
	writeJSON(w, http.StatusOK, map[string]any{"signed_out": true, "kept": kept})
}

// setPassword sets, changes or (an empty new one) removes the atrium's password.
func (s *server) setPassword(w http.ResponseWriter, r *http.Request) {
	if s.notAtrium(w) {
		return
	}
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	now := timeNow()
	if s.tooMany(w, r, now, "Too many tries that didn't work. Wait a minute, then try again.") {
		return
	}
	had := s.Browsers.HasPassword()
	who := thisBrowser(r)
	if s.Window != "" {
		who = browsers.ThisMachine // the atrium's own window: no browser, and only this machine reaches it
	}
	if s.passwordErr(w, r, s.Browsers.SetPassword(who, req.Current, req.New), now) {
		return
	}
	switch {
	case req.New == "" && had:
		s.Logf("web: the atrium's password was removed")
	case req.New != "" && had:
		s.Logf("web: the atrium's password was changed")
	case req.New != "":
		s.Logf("web: the atrium's password was set")
	}
	writeJSON(w, http.StatusOK, map[string]any{"password_set": s.Browsers.HasPassword()})
}

// admin guards a step that changes who can reach the atrium or how it works (adding or removing a browser or device,
// pairing, settings), moves or replaces the atrium, or deletes for good. With a password set, the browser must have given it within browsers.ConfirmFor (confirmPassword);
// otherwise the answer is 403 "confirm_password" and the page asks for it, then tries again. The atrium's own window,
// and a device's server, which keeps no browser list, need no password.
func (s *server) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.Browsers == nil || s.Window != "" || s.Browsers.Confirmed(thisBrowser(r)) {
			next(w, r)
			return
		}
		fail(w, http.StatusForbidden, "confirm_password", "Enter the atrium's password to do this.")
	}
}

// confirmPassword takes the atrium's password before admin steps; it holds for browsers.ConfirmFor.
func (s *server) confirmPassword(w http.ResponseWriter, r *http.Request) {
	if s.notAtrium(w) {
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.failErr(w, err)
		return
	}
	now := timeNow()
	if s.tooMany(w, r, now, "Too many tries that didn't work. Wait a minute, then try again.") {
		return
	}
	if s.passwordErr(w, r, s.Browsers.Confirm(thisBrowser(r), req.Password), now) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"confirmed": true, "for_minutes": int(browsers.ConfirmFor.Minutes())})
}

func (s *server) listBrowsers(w http.ResponseWriter, r *http.Request) {
	if s.notAtrium(w) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"browsers": s.browserList(r)})
}

// newBrowserLink makes a one-time link for another browser, as an address and
// a QR code. The address uses the name this browser reached the atrium by,
// which the guard has already checked.
func (s *server) newBrowserLink(w http.ResponseWriter, r *http.Request) {
	if s.notAtrium(w) {
		return
	}
	if s.Window != "" && s.LinkHost == "" { // the window's own address means nothing to another device
		fail(w, http.StatusConflict, "not_on_network", "Other devices can't reach this atrium's web page. Start it with --addr to put it on the network first.")
		return
	}
	secret, expires, err := s.Browsers.NewLink(browsers.LinkLife)
	if err != nil {
		s.failErr(w, err)
		return
	}
	host := s.LinkHost
	if host == "" {
		host = r.Host
	}
	url := JoinURL(r.TLS != nil, host, secret)
	svg, err := qrSVG(url)
	if err != nil {
		s.failErr(w, err)
		return
	}
	out := map[string]any{"url": url, "qr_svg": svg, "expires_at": expires}
	if s.CA != nil {
		// The other device installs the atrium's certificate first, once.
		caURL := scheme(r) + "://" + host + "/ca.crt"
		caSVG, err := qrSVG(caURL)
		if err != nil {
			s.failErr(w, err)
			return
		}
		out["ca"] = map[string]any{"url": caURL, "qr_svg": caSVG, "fingerprint": s.CA.Fingerprint}
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *server) removeBrowser(w http.ResponseWriter, r *http.Request) {
	if s.notAtrium(w) {
		return
	}
	id := r.PathValue("id")
	if err := s.Browsers.Remove(id); errors.Is(err, browsers.ErrNotFound) {
		fail(w, http.StatusNotFound, "not_found", "That browser wasn't found.")
		return
	} else if err != nil {
		s.failErr(w, err)
		return
	}
	self := id == thisBrowser(r)
	if self {
		clearSession(w, r)
	}
	writeJSON(w, http.StatusOK, map[string]any{"browsers": s.browserList(r), "signed_out": self})
}

// JoinURL is the address a new browser opens (https is how it reaches the atrium). The secret is in the part after
// "#", which browsers never send to a server, so it stays out of logs and
// Referer headers; the page reads it and posts it.
func JoinURL(https bool, host, secret string) string {
	scheme := "http"
	if https {
		scheme = "https"
	}
	return scheme + "://" + host + "/#/join/" + secret
}

// qrSVG draws text as a QR code. It is black on white whatever the theme:
// that is what phone cameras read best.
func qrSVG(text string) (string, error) {
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		return "", err
	}
	const quiet = 4 // the blank border scanners need
	n := c.Size + 2*quiet
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n, n, n, n)
	for y := 0; y < c.Size; y++ {
		for x := 0; x < c.Size; x++ {
			if c.Black(x, y) {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+quiet, y+quiet)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}
