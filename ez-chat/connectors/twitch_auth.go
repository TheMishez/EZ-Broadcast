package connectors

// Log in with Twitch, using Twitch's device code flow: EZ Chat shows a short
// code, the streamer approves it on twitch.tv, and EZ Chat gets a token. No
// password or client secret passes through EZ Chat. The token is kept in
// twitch-login.json next to ez-chat.json and refreshed as needed.
//
// The login is only used for what anonymous chat can't see: follows (EventSub).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// TwitchClientID is the EZGG Live app registered on dev.twitch.tv (a public
// client: no secret).
const TwitchClientID = "8bhi0bxbrjal85r9tyoxzibtq1aj92"

// What EZ Chat asks for: reading the channel's follows.
const twitchScopes = "moderator:read:followers"

// Overridden in tests.
var (
	twitchIDURL       = "https://id.twitch.tv"
	twitchAPIURL      = "https://api.twitch.tv/helix"
	twitchEventSubURL = "wss://eventsub.wss.twitch.tv/ws"
)

var errTwitchLoggedOut = errors.New("not logged in to Twitch")

type twitchToken struct {
	Access  string    `json:"access_token"`
	Refresh string    `json:"refresh_token"`
	Expires time.Time `json:"expires_at"`
	Login   string    `json:"login"`
	UserID  string    `json:"user_id"`
}

// TwitchDeviceCode is what the streamer types (or confirms) on twitch.tv/activate.
type TwitchDeviceCode struct {
	UserCode string    `json:"userCode"`
	URI      string    `json:"uri"`
	Expires  time.Time `json:"expires"`
}

// TwitchAuthStatus is what the dock shows.
type TwitchAuthStatus struct {
	LoggedIn bool              `json:"loggedIn"`
	Login    string            `json:"login,omitempty"`
	Pending  *TwitchDeviceCode `json:"pending,omitempty"`
	Error    string            `json:"error,omitempty"`   // the last login attempt's problem
	Follows  string            `json:"follows,omitempty"` // "on", or why follows aren't coming in
}

type TwitchAuth struct {
	path string
	// OnChange runs after logging in or out (EZ Chat reconnects Twitch).
	OnChange func()

	mu      sync.Mutex
	tok     *twitchToken
	pending *TwitchDeviceCode
	cancel  context.CancelFunc
	err     string
	follows string
}

// NewTwitchAuth loads a saved login from path, if there is one.
func NewTwitchAuth(path string) *TwitchAuth {
	a := &TwitchAuth{path: path}
	if b, err := os.ReadFile(path); err == nil {
		var t twitchToken
		if json.Unmarshal(b, &t) == nil && t.Access != "" {
			a.tok = &t
		}
	}
	return a
}

func (a *TwitchAuth) Status() TwitchAuthStatus {
	a.mu.Lock()
	defer a.mu.Unlock()
	st := TwitchAuthStatus{Error: a.err, Follows: a.follows}
	if a.tok != nil {
		st.LoggedIn, st.Login = true, a.tok.Login
	}
	if a.pending != nil && time.Now().Before(a.pending.Expires) {
		p := *a.pending
		st.Pending = &p
	}
	return st
}

// LoggedIn reports the logged-in Twitch login name ("" = not logged in).
func (a *TwitchAuth) LoggedIn() string {
	if a == nil {
		return ""
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tok == nil {
		return ""
	}
	return a.tok.Login
}

func (a *TwitchAuth) setFollows(s string) {
	a.mu.Lock()
	a.follows = s
	a.mu.Unlock()
}

func (a *TwitchAuth) changed() {
	if a.OnChange != nil {
		a.OnChange()
	}
}

func (a *TwitchAuth) save(t *twitchToken) error {
	b, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	tmp := a.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, a.path)
}

// twitchForm POSTs a form to Twitch's login server and returns the body and status.
func twitchForm(ctx context.Context, path string, form url.Values) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", twitchIDURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", userAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return b, resp.StatusCode, err
}

// twitchErrMessage pulls "message" out of a Twitch error reply.
func twitchErrMessage(b []byte) string {
	var e struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(b, &e)
	return e.Message
}

type twitchTokenReply struct {
	Access    string `json:"access_token"`
	Refresh   string `json:"refresh_token"`
	ExpiresIn int    `json:"expires_in"`
}

// Start begins a login: it returns the code to approve on twitch.tv and waits
// for the approval in the background.
func (a *TwitchAuth) Start() (TwitchDeviceCode, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 31*time.Minute)
	b, code, err := twitchForm(ctx, "/oauth2/device", url.Values{"client_id": {TwitchClientID}, "scopes": {twitchScopes}})
	if err != nil {
		cancel()
		return TwitchDeviceCode{}, err
	}
	var d struct {
		DeviceCode string `json:"device_code"`
		UserCode   string `json:"user_code"`
		URI        string `json:"verification_uri"`
		ExpiresIn  int    `json:"expires_in"`
		Interval   int    `json:"interval"`
	}
	if code != 200 || json.Unmarshal(b, &d) != nil || d.DeviceCode == "" || !strings.HasPrefix(d.URI, "https://") {
		cancel()
		return TwitchDeviceCode{}, fmt.Errorf("Twitch didn't start the login (%d %s)", code, twitchErrMessage(b))
	}
	dc := TwitchDeviceCode{UserCode: d.UserCode, URI: d.URI, Expires: time.Now().Add(time.Duration(d.ExpiresIn) * time.Second)}
	a.mu.Lock()
	if a.cancel != nil {
		a.cancel()
	}
	a.pending, a.cancel, a.err = &dc, cancel, ""
	a.mu.Unlock()
	go a.wait(ctx, cancel, d.DeviceCode, max(d.Interval, 1))
	return dc, nil
}

// wait polls Twitch until the code is approved, refused or expires.
func (a *TwitchAuth) wait(ctx context.Context, cancel context.CancelFunc, device string, interval int) {
	defer cancel()
	fail := func(msg string) {
		a.mu.Lock()
		a.pending, a.err = nil, msg
		a.mu.Unlock()
		a.changed()
	}
	for {
		if !sleepCtx(ctx, time.Duration(interval)*time.Second) {
			if ctx.Err() == context.DeadlineExceeded {
				fail("The login code expired. Click Log in with Twitch again.")
			}
			return
		}
		b, code, err := twitchForm(ctx, "/oauth2/token", url.Values{"client_id": {TwitchClientID}, "scopes": {twitchScopes},
			"device_code": {device}, "grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}})
		if err != nil {
			continue
		}
		if code != 200 {
			switch msg := twitchErrMessage(b); msg {
			case "authorization_pending":
				continue
			case "slow_down":
				interval += 5
				continue
			case "access_denied":
				fail("The login was declined on Twitch.")
				return
			default:
				fail("The login code expired. Click Log in with Twitch again.")
				return
			}
		}
		var r twitchTokenReply
		if json.Unmarshal(b, &r) != nil || r.Access == "" {
			fail("Twitch sent an unexpected reply.")
			return
		}
		t := &twitchToken{Access: r.Access, Refresh: r.Refresh, Expires: time.Now().Add(time.Duration(r.ExpiresIn) * time.Second)}
		if err := twitchValidate(ctx, t); err != nil {
			fail("Couldn't check the Twitch login: " + err.Error())
			return
		}
		if err := a.save(t); err != nil {
			fail("Couldn't save the Twitch login: " + err.Error())
			return
		}
		a.mu.Lock()
		a.tok, a.pending, a.err, a.follows = t, nil, "", ""
		a.mu.Unlock()
		a.changed()
		return
	}
}

// twitchValidate fills in who the token belongs to.
func twitchValidate(ctx context.Context, t *twitchToken) error {
	req, err := http.NewRequestWithContext(ctx, "GET", twitchIDURL+"/oauth2/validate", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "OAuth "+t.Access)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var v struct {
		Login  string `json:"login"`
		UserID string `json:"user_id"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&v) != nil || v.UserID == "" {
		return fmt.Errorf("Twitch said %d", resp.StatusCode)
	}
	t.Login, t.UserID = v.Login, v.UserID
	return nil
}

// Cancel stops waiting for a login code.
func (a *TwitchAuth) Cancel() {
	a.mu.Lock()
	if a.cancel != nil {
		a.cancel()
	}
	a.pending, a.cancel = nil, nil
	a.mu.Unlock()
}

// Logout forgets the login and tells Twitch to revoke the token.
func (a *TwitchAuth) Logout() {
	a.Cancel()
	a.mu.Lock()
	t := a.tok
	a.tok, a.follows, a.err = nil, "", ""
	a.mu.Unlock()
	_ = os.Remove(a.path)
	if t != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_, _, _ = twitchForm(ctx, "/oauth2/revoke", url.Values{"client_id": {TwitchClientID}, "token": {t.Access}})
		cancel()
	}
	a.changed()
}

// Token returns a usable access token and the logged-in user's ID, refreshing
// it when it's about to expire (or when force is set, after a 401).
func (a *TwitchAuth) Token(ctx context.Context, force bool) (string, string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tok == nil {
		return "", "", errTwitchLoggedOut
	}
	if !force && time.Until(a.tok.Expires) > 5*time.Minute {
		return a.tok.Access, a.tok.UserID, nil
	}
	b, code, err := twitchForm(ctx, "/oauth2/token", url.Values{"client_id": {TwitchClientID},
		"grant_type": {"refresh_token"}, "refresh_token": {a.tok.Refresh}})
	if err != nil {
		return "", "", err
	}
	var r twitchTokenReply
	if code == 400 || code == 401 {
		// The refresh token is used up or revoked: the streamer logs in again.
		a.tok, a.err = nil, "Your Twitch login expired. Log in again."
		_ = os.Remove(a.path)
		return "", "", errTwitchLoggedOut
	}
	if code != 200 || json.Unmarshal(b, &r) != nil || r.Access == "" {
		return "", "", fmt.Errorf("couldn't refresh the Twitch login (%d)", code)
	}
	a.tok.Access, a.tok.Expires = r.Access, time.Now().Add(time.Duration(r.ExpiresIn)*time.Second)
	if r.Refresh != "" {
		a.tok.Refresh = r.Refresh
	}
	_ = a.save(a.tok)
	return a.tok.Access, a.tok.UserID, nil
}
