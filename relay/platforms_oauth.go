// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Shared parts of the platform logins: the "device" login (the user opens a page on the platform, types a short code
// and allows access; nothing is typed into this program), token refresh, and small helpers.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func urlQueryEscape(s string) string             { return url.QueryEscape(s) }
func limitReader(r io.Reader, n int64) io.Reader { return io.LimitReader(r, n) }
func itoa(n int64) string                        { return strconv.FormatInt(n, 10) }

// loginFlow is a login that waits for the user.
type loginFlow struct {
	userCode string
	url      string
	expires  time.Time
	cancel   context.CancelFunc
	state    string // kick: the value that comes back to the redirect address
	verifier string // kick: PKCE
	redirect string
}

type tokenResp struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Error        string `json:"error"`
	Message      string `json:"message"`
	Desc         string `json:"error_description"`
}

func (t tokenResp) errText() string { return firstNonEmpty(t.Error, t.Message) }

type deviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	VerificationURL string `json:"verification_url"` // Google writes it this way
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

func (c *connections) postForm(ctx context.Context, u string, form url.Values, hdr map[string]string, out interface{}) (int, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", u, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, errors.New("cannot reach the platform")
	}
	defer resp.Body.Close()
	if out != nil {
		json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
	}
	return resp.StatusCode, nil
}

// deviceStart asks the platform for a code the user types on the platform's page.
func (c *connections) deviceStart(ctx context.Context, u string, form url.Values) (*deviceCode, error) {
	var d deviceCode
	code, err := c.postForm(ctx, u, form, nil, &d)
	if err != nil {
		return nil, err
	}
	if code != 200 || d.DeviceCode == "" || d.UserCode == "" {
		return nil, errors.New("The platform did not start the login. Check the Client ID" + map[bool]string{true: " and the secret", false: ""}[form.Get("client_secret") != ""] + ".")
	}
	if d.VerificationURI == "" {
		d.VerificationURI = d.VerificationURL
	}
	if d.Interval < 2 {
		d.Interval = 5
	}
	if d.ExpiresIn <= 0 || d.ExpiresIn > 1800 {
		d.ExpiresIn = 600
	}
	return &d, nil
}

// devicePoll waits until the user has allowed access (or the code ran out).
func (c *connections) devicePoll(ctx context.Context, tokenURL string, form url.Values, d *deviceCode) (*tokenResp, error) {
	interval := time.Duration(d.Interval) * time.Second
	deadline := c.now().Add(time.Duration(d.ExpiresIn) * time.Second)
	for c.now().Before(deadline) {
		if !c.sleep(ctx, interval) {
			return nil, context.Canceled
		}
		var t tokenResp
		code, err := c.postForm(ctx, tokenURL, form, nil, &t)
		if err != nil {
			continue
		}
		if code == 200 && t.AccessToken != "" {
			return &t, nil
		}
		switch t.errText() {
		case "authorization_pending":
		case "slow_down":
			interval += 5 * time.Second
		case "access_denied":
			return nil, errors.New("Access was not allowed.")
		default:
			if code >= 400 && code < 500 && t.errText() != "" && !strings.Contains(t.errText(), "pending") {
				return nil, errors.New("The platform refused the login (" + plainText(t.errText(), 60) + ").")
			}
		}
	}
	return nil, errors.New("The code ran out. Start the login again.")
}

// refresh gets a new access token. A refusal (the login was withdrawn) is an error with errLoginGone inside.
var errLoginGone = errors.New("The login is no longer valid. Connect again.")

func (c *connections) refresh(ctx context.Context, tokenURL string, form url.Values) (*tokenResp, error) {
	var t tokenResp
	code, err := c.postForm(ctx, tokenURL, form, nil, &t)
	if err != nil {
		return nil, err
	}
	if code == 200 && t.AccessToken != "" {
		return &t, nil
	}
	if code == 400 || code == 401 {
		return nil, errLoginGone
	}
	return nil, errors.New("The platform did not renew the login (answer " + strconv.Itoa(code) + ").")
}

func (c *connections) getJSON(ctx context.Context, u string, hdr map[string]string, out interface{}) (int, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, errors.New("cannot reach the platform")
	}
	defer resp.Body.Close()
	if out != nil {
		json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out)
	}
	return resp.StatusCode, nil
}

func (c *connections) postJSON(ctx context.Context, u string, body interface{}, hdr map[string]string, out interface{}) (int, error) {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, "POST", u, strings.NewReader(string(b)))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, errors.New("cannot reach the platform")
	}
	defer resp.Body.Close()
	if out != nil {
		json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
	}
	return resp.StatusCode, nil
}
