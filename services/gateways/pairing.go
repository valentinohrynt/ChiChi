package gateways

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const pairingMaxResponse = 256 << 10

var instagramUsernamePattern = regexp.MustCompile(`^[A-Za-z0-9._]{1,30}$`)

func pairingClient() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("redirect denied")
		},
	}
}

func pairingBaseURL(raw string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" || len(trimmed) > 2048 {
		return "", errors.New("invalid service address")
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("invalid service address")
	}
	return strings.TrimRight(rewriteLoopbackForContainer(trimmed), "/"), nil
}

func pairingWebhookURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 2048 {
		return "", errors.New("webhook URL is required")
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("invalid webhook URL")
	}
	if strings.HasSuffix(trimmed, "/") {
		trimmed = strings.TrimRight(trimmed, "/")
	}
	if u.Path == "" || u.Path == "/" {
		return "", errors.New("webhook URL must include the ChiChi webhook path")
	}
	return trimmed, nil
}

func pairingDo(ctx context.Context, method, target, username, password, profile string, payload any) (int, []byte, error) {
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return 0, nil, err
	}
	if username != "" || password != "" {
		req.SetBasicAuth(username, password)
	}
	if profile != "" && profile != "default" {
		req.Header.Set("X-GramRift-Profile", profile)
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := pairingClient().Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, pairingMaxResponse+1))
	if err != nil {
		return res.StatusCode, nil, err
	}
	if len(raw) > pairingMaxResponse {
		return res.StatusCode, nil, errors.New("upstream response too large")
	}
	return res.StatusCode, raw, nil
}

func pairingMessage(raw []byte, fallback string) string {
	var body struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &body) == nil {
		msg := strings.TrimSpace(body.Error)
		if msg == "" {
			msg = strings.TrimSpace(body.Message)
		}
		if msg != "" {
			runes := []rune(msg)
			if len(runes) > 200 {
				msg = string(runes[:200])
			}
			return msg
		}
	}
	return fallback
}

func normalizePhoneDigits(value string) string {
	var b strings.Builder
	for _, r := range value {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func phoneMatchesDevice(input, phoneNumber, jid string) bool {
	in := normalizePhoneDigits(input)
	if in == "" {
		return false
	}
	candidates := []string{normalizePhoneDigits(phoneNumber)}
	if at := strings.Index(jid, "@"); at > 0 {
		candidates = append(candidates, normalizePhoneDigits(jid[:at]))
	}
	trimmed := strings.TrimLeft(in, "0")
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if in == candidate {
			return true
		}
		if trimmed != "" && len(trimmed) >= 8 && strings.HasSuffix(candidate, trimmed) {
			return true
		}
	}
	return false
}

func sameWebhookURL(a, b string) bool {
	return strings.EqualFold(strings.TrimRight(strings.TrimSpace(a), "/"), strings.TrimRight(strings.TrimSpace(b), "/"))
}

type gowaDevice struct {
	ID          string `json:"id"`
	PhoneNumber string `json:"phone_number"`
	DisplayName string `json:"display_name"`
	State       string `json:"state"`
	JID         string `json:"jid"`
}

func decodeGOWADevices(raw json.RawMessage) ([]gowaDevice, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, errors.New("GOWA returned no device data")
	}
	if trimmed[0] == '[' {
		var devices []gowaDevice
		if err := json.Unmarshal(trimmed, &devices); err != nil {
			return nil, errors.New("GOWA returned an invalid device list")
		}
		return devices, nil
	}
	var page struct {
		Data []gowaDevice `json:"data"`
	}
	if err := json.Unmarshal(trimmed, &page); err != nil {
		return nil, errors.New("GOWA returned an invalid device list")
	}
	return page.Data, nil
}

type GOWAPairingRequest struct {
	URL        string
	Username   string
	Password   string
	Phone      string
	WebhookURL string
	Secret     string
}

type GOWAPairingResult struct {
	DeviceID    string
	PhoneNumber string
	DisplayName string
}

// PairGOWA resolves an authenticated GOWA device by phone number and points
// that device's signed webhook at ChiChi. It never logs in or creates devices.
func PairGOWA(ctx context.Context, req GOWAPairingRequest) (GOWAPairingResult, error) {
	var result GOWAPairingResult
	base, err := pairingBaseURL(req.URL)
	if err != nil {
		return result, errors.New("Enter a valid GOWA service address.")
	}
	if strings.TrimSpace(req.Username) == "" || req.Password == "" {
		return result, errors.New("Enter the GOWA service username and password.")
	}
	if normalizePhoneDigits(req.Phone) == "" {
		return result, errors.New("Enter the WhatsApp phone number registered in GOWA.")
	}
	webhookURL, err := pairingWebhookURL(req.WebhookURL)
	if err != nil {
		return result, err
	}
	if len(req.Secret) < 32 || len(req.Secret) > 1024 {
		return result, errors.New("The webhook signing secret is invalid.")
	}
	status, raw, err := pairingDo(ctx, http.MethodGet, base+"/devices", req.Username, req.Password, "", nil)
	if err != nil {
		return result, errors.New("GOWA did not respond. Check that the service is running and reachable.")
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return result, errors.New("GOWA rejected the username or password.")
	}
	if status < 200 || status >= 300 {
		return result, fmt.Errorf("GOWA returned HTTP %d while listing devices.", status)
	}
	var envelope struct {
		Code    string          `json:"code"`
		Message string          `json:"message"`
		Results json.RawMessage `json:"results"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return result, errors.New("GOWA returned an invalid device list.")
	}
	if envelope.Code != "" && !strings.EqualFold(envelope.Code, "SUCCESS") {
		return result, fmt.Errorf("GOWA could not list devices: %s", pairingMessage(raw, "request failed"))
	}
	devices, err := decodeGOWADevices(envelope.Results)
	if err != nil {
		return result, err
	}
	matches := make([]gowaDevice, 0, 1)
	for _, device := range devices {
		if phoneMatchesDevice(req.Phone, device.PhoneNumber, device.JID) {
			matches = append(matches, device)
		}
	}
	if len(matches) == 0 {
		return result, errors.New("No GOWA device matches that phone number. Pair the WhatsApp account in GOWA first.")
	}
	if len(matches) > 1 {
		return result, errors.New("More than one GOWA device matches that phone number. Enter the full international number.")
	}
	device := matches[0]
	if !idPattern.MatchString(device.ID) {
		return result, errors.New("GOWA returned an invalid device ID.")
	}
	if !strings.EqualFold(strings.TrimSpace(device.State), "logged_in") {
		return result, errors.New("That GOWA device is not signed in. Finish WhatsApp authentication in GOWA first.")
	}
	// Confirm the device is really authenticated; older GOWA builds without the
	// status endpoint still fall back to the logged_in device state above.
	status, statusRaw, err := pairingDo(ctx, http.MethodGet, base+"/devices/"+url.PathEscape(device.ID)+"/status", req.Username, req.Password, "", nil)
	if err != nil {
		return result, errors.New("GOWA did not respond while checking the device status.")
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return result, errors.New("GOWA rejected the username or password.")
	}
	if status == http.StatusOK {
		var st struct {
			Results struct {
				IsLoggedIn  *bool `json:"is_logged_in"`
				IsConnected *bool `json:"is_connected"`
			} `json:"results"`
		}
		if json.Unmarshal(statusRaw, &st) == nil {
			if st.Results.IsLoggedIn != nil && !*st.Results.IsLoggedIn {
				return result, errors.New("That GOWA device is not signed in. Finish WhatsApp authentication in GOWA first.")
			}
			if st.Results.IsConnected != nil && !*st.Results.IsConnected {
				return result, errors.New("That GOWA device is signed in but not connected. Wait for GOWA to reconnect, then try again.")
			}
		}
	} else if status != http.StatusNotFound {
		return result, fmt.Errorf("GOWA returned HTTP %d while checking device status.", status)
	}
	patch := map[string]any{
		"webhook_url":    webhookURL,
		"webhook_secret": req.Secret,
		"webhook_events": "message,message.ack",
	}
	status, patchRaw, err := pairingDo(ctx, http.MethodPatch, base+"/devices/"+url.PathEscape(device.ID)+"/webhook", req.Username, req.Password, "", patch)
	if err != nil {
		return result, errors.New("GOWA did not respond while configuring the device webhook.")
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return result, errors.New("GOWA rejected the username or password.")
	}
	if status == http.StatusNotFound || status == http.StatusMethodNotAllowed {
		return result, errors.New("This GOWA version does not support automatic per-device webhook pairing.")
	}
	if status < 200 || status >= 300 {
		return result, fmt.Errorf("GOWA rejected the webhook configuration: %s", pairingMessage(patchRaw, "request failed"))
	}
	var patched struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(patchRaw, &patched) == nil && patched.Code != "" && !strings.EqualFold(patched.Code, "SUCCESS") {
		return result, fmt.Errorf("GOWA rejected the webhook configuration: %s", pairingMessage(patchRaw, "request failed"))
	}
	// Verify the stored device webhook without reading or logging its secret.
	status, verifyRaw, err := pairingDo(ctx, http.MethodGet, base+"/devices/"+url.PathEscape(device.ID)+"/webhook", req.Username, req.Password, "", nil)
	if err == nil && status == http.StatusOK {
		var stored struct {
			Results struct {
				WebhookURL       string `json:"webhook_url"`
				WebhookEvents    string `json:"webhook_events"`
				WebhookSecretSet bool   `json:"webhook_secret_set"`
			} `json:"results"`
		}
		if json.Unmarshal(verifyRaw, &stored) == nil && strings.TrimSpace(stored.Results.WebhookURL) != "" {
			if !sameWebhookURL(stored.Results.WebhookURL, webhookURL) {
				return result, errors.New("GOWA did not retain the configured webhook URL.")
			}
			if !strings.Contains(stored.Results.WebhookEvents, "message") {
				return result, errors.New("GOWA did not retain the message webhook event.")
			}
			if !stored.Results.WebhookSecretSet {
				return result, errors.New("GOWA did not retain the webhook signing secret.")
			}
		}
	}
	result.DeviceID = device.ID
	result.PhoneNumber = device.PhoneNumber
	result.DisplayName = device.DisplayName
	return result, nil
}

type GramRiftPairingRequest struct {
	URL           string
	AdminUsername string
	AdminPassword string
	Username      string
	Profile       string
	WebhookURL    string
	KeyLabel      string
}

type GramRiftPairingResult struct {
	AccountID string
	Profile   string
	KeyID     string
	Token     string
	Secret    string
	OldKeyIDs []string
}

// GramRiftUsesRemoteBrowser reports whether the selected GramRift service is
// running in the container browser deployment, where webhook destinations must
// use host.docker.internal to reach ChiChi's published loopback gate.
func GramRiftUsesRemoteBrowser(ctx context.Context, baseURL, adminUsername, adminPassword string) (bool, error) {
	base, err := pairingBaseURL(baseURL)
	if err != nil {
		return false, err
	}
	status, raw, err := pairingDo(ctx, http.MethodGet, base+"/app/hosting", adminUsername, adminPassword, "", nil)
	if err != nil {
		return false, err
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return false, errors.New("GramRift rejected the administrator username or password.")
	}
	if status < 200 || status >= 300 {
		return false, fmt.Errorf("GramRift returned HTTP %d while checking hosting mode.", status)
	}
	var hosting struct {
		RemoteBrowser bool `json:"remote_browser"`
	}
	if err := json.Unmarshal(raw, &hosting); err != nil {
		return false, errors.New("GramRift returned an invalid hosting response.")
	}
	return hosting.RemoteBrowser, nil
}

func normalizeInstagramUsername(value string) (string, error) {
	username := strings.TrimPrefix(strings.TrimSpace(value), "@")
	if !instagramUsernamePattern.MatchString(username) {
		return "", errors.New("Enter a valid Instagram username (letters, numbers, dots and underscores only).")
	}
	return username, nil
}

// PairGramRift resolves the Instagram username against the active GramRift
// profile, creates a profile-scoped chatbot key and configures the profile
// webhook to call ChiChi. Secrets are returned only to the caller for encrypted
// storage and never logged.
func PairGramRift(ctx context.Context, req GramRiftPairingRequest) (GramRiftPairingResult, error) {
	var result GramRiftPairingResult
	base, err := pairingBaseURL(req.URL)
	if err != nil {
		return result, errors.New("Enter a valid GramRift service address.")
	}
	if strings.TrimSpace(req.AdminUsername) == "" || req.AdminPassword == "" {
		return result, errors.New("Enter the GramRift administrator username and password.")
	}
	username, err := normalizeInstagramUsername(req.Username)
	if err != nil {
		return result, err
	}
	webhookURL, err := pairingWebhookURL(req.WebhookURL)
	if err != nil {
		return result, err
	}
	profileID := strings.TrimSpace(req.Profile)
	if profileID == "" {
		profileID = "default"
	}
	if !profilePattern.MatchString(profileID) {
		return result, errors.New("Invalid GramRift profile name.")
	}
	keyLabel := strings.TrimSpace(req.KeyLabel)
	if keyLabel == "" {
		keyLabel = "ChiChi auto-pair"
	}
	if len([]rune(keyLabel)) > 100 {
		keyLabel = string([]rune(keyLabel)[:100])
	}
	// 1. Inspect profiles and confirm the selected profile has a connected session.
	status, raw, err := pairingDo(ctx, http.MethodGet, base+"/app/profiles", req.AdminUsername, req.AdminPassword, "", nil)
	if err != nil {
		return result, errors.New("GramRift did not respond. Check that the service is running and reachable.")
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return result, errors.New("GramRift rejected the administrator username or password.")
	}
	if status < 200 || status >= 300 {
		return result, fmt.Errorf("GramRift returned HTTP %d while listing profiles.", status)
	}
	var profiles []struct {
		ID        string `json:"id"`
		Label     string `json:"label"`
		AccountID string `json:"account_id"`
		Active    bool   `json:"active"`
		Archived  bool   `json:"archived"`
		Saved     bool   `json:"saved"`
		State     string `json:"state"`
	}
	if err := json.Unmarshal(raw, &profiles); err != nil {
		return result, errors.New("GramRift returned an invalid profile list.")
	}
	var selected *struct {
		ID        string `json:"id"`
		Label     string `json:"label"`
		AccountID string `json:"account_id"`
		Active    bool   `json:"active"`
		Archived  bool   `json:"archived"`
		Saved     bool   `json:"saved"`
		State     string `json:"state"`
	}
	for i := range profiles {
		if profiles[i].ID == profileID {
			selected = &profiles[i]
			break
		}
	}
	if selected == nil {
		return result, fmt.Errorf("GramRift profile %q was not found.", profileID)
	}
	if selected.Archived || !numeric.MatchString(selected.AccountID) {
		return result, fmt.Errorf("GramRift profile %q has no connected Instagram account.", profileID)
	}
	if !strings.EqualFold(selected.State, "CONNECTED") {
		return result, fmt.Errorf("GramRift profile %q is not connected. Finish Instagram login or reconnect in GramRift first.", profileID)
	}
	// 2. Resolve the supplied Instagram username in the selected profile and
	// verify it is the account authenticated in GramRift.
	status, raw, err = pairingDo(ctx, http.MethodGet, base+"/user/"+url.PathEscape(username), req.AdminUsername, req.AdminPassword, profileID, nil)
	if err != nil {
		return result, errors.New("GramRift did not respond while resolving the Instagram username.")
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return result, errors.New("GramRift rejected the administrator username or password.")
	}
	if status == http.StatusNotFound {
		return result, fmt.Errorf("Instagram username @%s was not found.", username)
	}
	if status < 200 || status >= 300 {
		return result, fmt.Errorf("GramRift could not resolve @%s: %s", username, pairingMessage(raw, "lookup failed"))
	}
	var lookup struct {
		ID       string `json:"id"`
		Username string `json:"username"`
	}
	if err := json.Unmarshal(raw, &lookup); err != nil || !numeric.MatchString(lookup.ID) {
		return result, errors.New("GramRift returned an invalid username lookup response.")
	}
	if lookup.ID != selected.AccountID {
		return result, fmt.Errorf("Instagram @%s does not match the account authenticated in GramRift profile %q.", username, profileID)
	}
	// 3. Snapshot existing auto-pair keys so stale ones can be revoked after save.
	oldKeyIDs := []string{}
	if status, raw, err := pairingDo(ctx, http.MethodGet, base+"/app/keys", req.AdminUsername, req.AdminPassword, "", nil); err == nil && status == http.StatusOK {
		var keys []struct {
			ID      string `json:"id"`
			Label   string `json:"label"`
			Profile string `json:"profile"`
			Scope   string `json:"scope"`
		}
		if json.Unmarshal(raw, &keys) == nil {
			for _, key := range keys {
				if key.Label == keyLabel && key.Profile == profileID && key.Scope == "chatbot" {
					oldKeyIDs = append(oldKeyIDs, key.ID)
				}
			}
		}
	}
	// 4. Create a profile-scoped chatbot integration key.
	status, raw, err = pairingDo(ctx, http.MethodPost, base+"/app/keys", req.AdminUsername, req.AdminPassword, profileID, map[string]any{
		"label": keyLabel, "profile": profileID, "scope": "chatbot",
	})
	if err != nil {
		return result, errors.New("GramRift did not respond while creating the integration key.")
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return result, errors.New("GramRift rejected the administrator username or password.")
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return result, fmt.Errorf("GramRift rejected the integration key: %s", pairingMessage(raw, "request failed"))
	}
	var created struct {
		Key struct {
			ID string `json:"id"`
		} `json:"key"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &created); err != nil || strings.TrimSpace(created.Token) == "" {
		return result, errors.New("GramRift returned an invalid integration key response.")
	}
	// 5. Configure the profile webhook. Revoke the new key if this fails.
	status, raw, err = pairingDo(ctx, http.MethodPost, base+"/app/chatbot/webhook", req.AdminUsername, req.AdminPassword, profileID, map[string]any{"url": webhookURL})
	if err != nil {
		_ = DeleteGramRiftKey(ctx, req.URL, req.AdminUsername, req.AdminPassword, profileID, created.Key.ID)
		return result, errors.New("GramRift did not respond while configuring the webhook.")
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		_ = DeleteGramRiftKey(ctx, req.URL, req.AdminUsername, req.AdminPassword, profileID, created.Key.ID)
		return result, errors.New("GramRift rejected the administrator username or password.")
	}
	if status == http.StatusConflict {
		_ = DeleteGramRiftKey(ctx, req.URL, req.AdminUsername, req.AdminPassword, profileID, created.Key.ID)
		return result, errors.New("GramRift says Instagram is not connected. Finish login or reconnect first.")
	}
	if status < 200 || status >= 300 {
		_ = DeleteGramRiftKey(ctx, req.URL, req.AdminUsername, req.AdminPassword, profileID, created.Key.ID)
		return result, fmt.Errorf("GramRift rejected the webhook configuration: %s", pairingMessage(raw, "request failed"))
	}
	var webhook struct {
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(raw, &webhook); err != nil || len(webhook.Secret) < 32 || len(webhook.Secret) > 1024 {
		_ = DeleteGramRiftKey(ctx, req.URL, req.AdminUsername, req.AdminPassword, profileID, created.Key.ID)
		return result, errors.New("GramRift returned an invalid webhook signing secret.")
	}
	result.AccountID = selected.AccountID
	result.Profile = profileID
	result.KeyID = created.Key.ID
	result.Token = created.Token
	result.Secret = webhook.Secret
	result.OldKeyIDs = oldKeyIDs
	return result, nil
}

// DeleteGramRiftKey removes a scoped integration key. Callers use it to clean
// up failed pairings or stale auto-pair keys; a missing key is treated as gone.
func DeleteGramRiftKey(ctx context.Context, baseURL, adminUsername, adminPassword, profile, keyID string) error {
	if strings.TrimSpace(keyID) == "" || len(keyID) > 64 {
		return nil
	}
	base, err := pairingBaseURL(baseURL)
	if err != nil {
		return err
	}
	status, _, err := pairingDo(ctx, http.MethodDelete, base+"/app/keys/"+url.PathEscape(keyID), adminUsername, adminPassword, profile, nil)
	if err != nil {
		return err
	}
	if status == http.StatusOK || status == http.StatusNoContent || status == http.StatusNotFound {
		return nil
	}
	return fmt.Errorf("GramRift key cleanup returned HTTP %d", status)
}
