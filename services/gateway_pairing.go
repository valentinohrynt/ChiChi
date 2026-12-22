package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"app/services/gateways"
	"app/services/runtimeoptions"
)

var pairingGatewayIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

type AutoPairInput struct {
	Type              string   `json:"type"`
	GatewayID         string   `json:"gateway_id"`
	Revision          string   `json:"revision"`
	URL               string   `json:"url"`
	Username          string   `json:"username"`
	Password          string   `json:"password"`
	Phone             string   `json:"phone"`
	InstagramUsername string   `json:"instagram_username"`
	Profile           string   `json:"profile"`
	WebhookURL        string   `json:"webhook_url"`
	Allowed           []string `json:"allowed"`
	AllowAll          *bool    `json:"allow_all"`
}

type AutoPairResult struct {
	OK         bool   `json:"ok"`
	Status     string `json:"status"`
	Message    string `json:"message"`
	GatewayID  string `json:"gateway_id,omitempty"`
	Type       string `json:"type,omitempty"`
	Account    string `json:"account,omitempty"`
	Device     string `json:"device,omitempty"`
	Profile    string `json:"profile,omitempty"`
	WebhookURL string `json:"webhook_url,omitempty"`
}

// AutoPairChannel resolves an already-authenticated GOWA device by phone
// number or GramRift profile by Instagram username, configures the gateway
// webhook to call ChiChi and saves the encrypted connection configuration.
func AutoPairChannel(ctx context.Context, in AutoPairInput) (AutoPairResult, error) {
	channelType := strings.ToLower(strings.TrimSpace(in.Type))
	if channelType != "gowa" && channelType != "gramrift" {
		return AutoPairResult{}, errors.New("Choose WhatsApp or Instagram to auto-pair.")
	}
	if baseServices(ctx).LiveEnabled {
		return AutoPairResult{}, errors.New("Turn off live customer messaging before changing gateways.")
	}
	old, revision, err := GatewaySnapshot(ctx)
	if err != nil {
		return AutoPairResult{}, errors.New("Gateway configuration is unavailable.")
	}
	if in.Revision != "" && in.Revision != revision {
		return AutoPairResult{}, errors.New("Gateway configuration changed. Reload the page and try again.")
	}
	gatewayID := strings.TrimSpace(in.GatewayID)
	if gatewayID == "" {
		ids := make([]string, 0, len(old))
		for id, connection := range old {
			if connection.Type == channelType {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		if len(ids) > 0 {
			gatewayID = ids[0]
		} else if channelType == "gowa" {
			gatewayID = "gowa"
		} else {
			gatewayID = "ig-shop"
		}
	}
	if !pairingGatewayIDPattern.MatchString(gatewayID) {
		return AutoPairResult{}, errors.New("Invalid connection name.")
	}
	existing, hasExisting := old[gatewayID]
	if hasExisting && existing.Type != channelType {
		return AutoPairResult{}, errors.New("That connection name belongs to another channel type.")
	}
	connection := gateways.Connection{Type: channelType, Enabled: true}
	if hasExisting {
		connection = existing
	}
	serviceURL := strings.TrimRight(strings.TrimSpace(in.URL), "/")
	if serviceURL == "" {
		if hasExisting {
			serviceURL = strings.TrimRight(existing.URL, "/")
		} else if channelType == "gowa" {
			serviceURL = "http://127.0.0.1:3000"
		} else {
			serviceURL = "http://127.0.0.1:18743"
		}
	}
	if u, parseErr := url.Parse(serviceURL); parseErr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return AutoPairResult{}, errors.New("Enter a valid gateway service address.")
	}
	if len(in.Allowed) > 0 {
		allowed := make([]string, 0, len(in.Allowed))
		for _, value := range in.Allowed {
			if value = strings.TrimSpace(value); value != "" {
				allowed = append(allowed, value)
			}
		}
		if len(allowed) > 1000 {
			return AutoPairResult{}, errors.New("Too many allowed test customers.")
		}
		connection.Allowed = allowed
	}
	if len(connection.Allowed) > 1000 || len(connection.Blocked) > 1000 {
		return AutoPairResult{}, errors.New("Too many sender IDs.")
	}
	if in.AllowAll != nil {
		connection.AllowAll = *in.AllowAll
	}
	if !connection.AllowAll && len(connection.Allowed) == 0 {
		return AutoPairResult{}, errors.New("Add at least one allowed test customer before auto-pairing, or allow all direct customers.")
	}
	webhookURL := strings.TrimSpace(in.WebhookURL)
	if channelType == "gowa" {
		if webhookURL == "" {
			webhookURL = defaultAutoPairWebhookURL(channelType, gatewayID)
		}
		if webhookURL == "" {
			return AutoPairResult{}, errors.New("Enter the ChiChi webhook URL that the gateway service can reach.")
		}
		if err := validateAutoPairWebhookURL(webhookURL, gatewayID); err != nil {
			return AutoPairResult{}, err
		}
		serviceUser := strings.TrimSpace(in.Username)
		if serviceUser == "" && hasExisting {
			serviceUser = existing.Username
		}
		servicePassword := in.Password
		if servicePassword == "" && hasExisting && existing.Type == "gowa" && existing.Auth == "basic" && existing.Username == serviceUser && strings.TrimRight(existing.URL, "/") == serviceURL {
			servicePassword = existing.Password
		}
		if serviceUser == "" || servicePassword == "" {
			return AutoPairResult{}, errors.New("Enter the GOWA service username and password.")
		}
		secret := ""
		if hasExisting && existing.Type == "gowa" && len(existing.Secret) >= 32 {
			secret = existing.Secret
		} else {
			secret, err = pairingSecret()
			if err != nil {
				return AutoPairResult{}, err
			}
		}
		paired, err := gateways.PairGOWA(ctx, gateways.GOWAPairingRequest{
			URL: serviceURL, Username: serviceUser, Password: servicePassword,
			Phone: in.Phone, WebhookURL: webhookURL, Secret: secret,
		})
		if err != nil {
			return AutoPairResult{}, err
		}
		connection.Type = "gowa"
		connection.URL = serviceURL
		connection.Account = paired.DeviceID
		connection.Device = paired.DeviceID
		connection.Profile = ""
		connection.Secret = secret
		connection.Auth = "basic"
		connection.Username = serviceUser
		connection.Password = servicePassword
		connection.Token = ""
		connection.Social = nil
		if !hasExisting {
			connection.Enabled = true
		}
		if err := SaveGateway(ctx, gatewayID, connection, revision); err != nil {
			return AutoPairResult{}, err
		}
		message := "WhatsApp paired with GOWA device " + paired.DeviceID + "."
		if strings.TrimSpace(paired.PhoneNumber) != "" {
			message = "WhatsApp paired with GOWA device " + paired.DeviceID + " (" + paired.PhoneNumber + ")."
		}
		return AutoPairResult{
			OK: true, Status: "paired", Message: message,
			GatewayID: gatewayID, Type: channelType, Account: paired.DeviceID, Device: paired.DeviceID, WebhookURL: webhookURL,
		}, nil
	}
	adminUser := strings.TrimSpace(in.Username)
	adminPassword := in.Password
	if adminUser == "" || adminPassword == "" {
		return AutoPairResult{}, errors.New("Enter the GramRift administrator username and password.")
	}
	if webhookURL == "" {
		webhookHost := "127.0.0.1"
		if remoteBrowser, e := gateways.GramRiftUsesRemoteBrowser(ctx, serviceURL, adminUser, adminPassword); e == nil && remoteBrowser {
			webhookHost = "host.docker.internal"
		}
		webhookURL = defaultAutoPairWebhookURLWithHost(channelType, gatewayID, webhookHost)
	}
	if webhookURL == "" {
		return AutoPairResult{}, errors.New("Enter the ChiChi webhook URL that the gateway service can reach.")
	}
	if err := validateAutoPairWebhookURL(webhookURL, gatewayID); err != nil {
		return AutoPairResult{}, err
	}
	paired, err := gateways.PairGramRift(ctx, gateways.GramRiftPairingRequest{
		URL: serviceURL, AdminUsername: adminUser, AdminPassword: adminPassword,
		Username: in.InstagramUsername, Profile: in.Profile, WebhookURL: webhookURL,
		KeyLabel: "ChiChi auto-pair " + gatewayID,
	})
	if err != nil {
		return AutoPairResult{}, err
	}
	connection.Type = "gramrift"
	connection.URL = serviceURL
	connection.Account = paired.AccountID
	connection.Device = ""
	connection.Profile = paired.Profile
	connection.Secret = paired.Secret
	connection.Auth = "bearer"
	connection.Token = paired.Token
	connection.Username = ""
	connection.Password = ""
	connection.Social = nil
	if !hasExisting {
		connection.Enabled = true
	}
	if err := SaveGateway(ctx, gatewayID, connection, revision); err != nil {
		_ = gateways.DeleteGramRiftKey(ctx, serviceURL, adminUser, adminPassword, paired.Profile, paired.KeyID)
		return AutoPairResult{}, err
	}
	for _, oldKey := range paired.OldKeyIDs {
		if oldKey != paired.KeyID {
			_ = gateways.DeleteGramRiftKey(ctx, serviceURL, adminUser, adminPassword, paired.Profile, oldKey)
		}
	}
	return AutoPairResult{
		OK: true, Status: "paired",
		Message:    "Instagram paired with GramRift profile " + paired.Profile + " (account " + paired.AccountID + ").",
		GatewayID:  gatewayID,
		Type:       channelType,
		Account:    paired.AccountID,
		Profile:    paired.Profile,
		WebhookURL: webhookURL,
	}, nil
}

func pairingSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", errors.New("Could not generate a webhook signing secret.")
	}
	return hex.EncodeToString(b), nil
}

func defaultAutoPairWebhookURL(channelType, gatewayID string) string {
	path := "/api/webhooks/" + gatewayID
	if listen := strings.TrimSpace(runtimeoptions.Get("CHICHI_WEBHOOK_GATE_LISTEN")); listen != "" {
		if _, port, err := net.SplitHostPort(listen); err == nil && port != "" {
			if channelType == "gowa" {
				host := strings.TrimSpace(runtimeoptions.Get("CHICHI_WEBHOOK_GATE_HOST"))
				if host == "" {
					host = "host.docker.internal"
				}
				return "http://" + host + ":" + port + path
			}
			return "http://127.0.0.1:" + port + path
		}
	}
	if base := strings.TrimRight(strings.TrimSpace(runtimeoptions.Get("APP_URL")), "/"); base != "" {
		return base + path
	}
	return ""
}

func defaultAutoPairWebhookURLWithHost(channelType, gatewayID, host string) string {
	path := "/api/webhooks/" + gatewayID
	port := ""
	if listen := strings.TrimSpace(runtimeoptions.Get("CHICHI_WEBHOOK_GATE_LISTEN")); listen != "" {
		if _, parsed, err := net.SplitHostPort(listen); err == nil {
			port = parsed
		}
	}
	if port != "" {
		return "http://" + host + ":" + port + path
	}
	if base := strings.TrimRight(strings.TrimSpace(runtimeoptions.Get("APP_URL")), "/"); base != "" {
		return base + path
	}
	return ""
}

func validateAutoPairWebhookURL(raw, gatewayID string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("Enter a valid ChiChi webhook URL.")
	}
	want := "/api/webhooks/" + gatewayID
	if strings.TrimRight(u.Path, "/") != want {
		return errors.New("The webhook URL path must end with " + want + ".")
	}
	return nil
}
