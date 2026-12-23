package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"screengate/internal/screenpolicy"
	"screengate/internal/sessiondiag"
)

// Bump for each client release, including fixes distributed by the updater.
const clientVersion = "2026.12.23.1"

type heartbeat struct {
	SessionDiagnostics *sessiondiag.Report `json:"session_diagnostics,omitempty"`
	Usage              *usageBatch         `json:"usage,omitempty"`
	DeviceID           string              `json:"device_id"`
	User               string              `json:"user"`
	HeartbeatID        string              `json:"heartbeat_id"`
	ActivityDate       string              `json:"activity_date,omitempty"`
	SessionState       string              `json:"session_state"`
	ActiveSeconds      int                 `json:"active_seconds"`
	ReportedAt         time.Time           `json:"reported_at"`
}

type response struct {
	Policy           *screenpolicy.Rules `json:"policy,omitempty"`
	UsageAck         string              `json:"usage_ack,omitempty"`
	Timezone         string              `json:"timezone,omitempty"`
	Action           string              `json:"action"`
	PolicyVersion    int                 `json:"policy_version"`
	RemainingSeconds int                 `json:"remaining_seconds"`
	QuotaSeconds     int                 `json:"quota_seconds"`
	LeaseSeconds     int                 `json:"lease_seconds"`
	Reason           string              `json:"reason"`
	ServerTime       time.Time           `json:"server_time"`
	PolicyDate       string              `json:"policy_date"`
	NextTransitionAt time.Time           `json:"next_transition_at"`
	NextLockAt       time.Time           `json:"next_lock_at"`
}

type focusEvent struct {
	Type          string    `json:"type"`
	DeviceID      string    `json:"device_id"`
	User          string    `json:"user"`
	PreviousApp   string    `json:"previous_app"`
	ActiveSeconds int       `json:"active_seconds"`
	Timestamp     time.Time `json:"timestamp"`
}

type httpStatusError struct{ status int }

func (e httpStatusError) Error() string { return fmt.Sprintf("server returned HTTP %d", e.status) }

func authenticationFailed(err error) bool {
	var status httpStatusError
	return errors.As(err, &status) && (status.status == http.StatusUnauthorized || status.status == http.StatusForbidden)
}

func validateEndpoint(endpoint string) (string, error) {
	endpoint = strings.TrimSpace(endpoint)
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("server must be an http(s) URL without credentials, query or fragment")
	}
	if parsed.Path != "/heartbeat" {
		return "", errors.New("server URL must end in /heartbeat")
	}
	return parsed.String(), nil
}

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 8 * time.Second,
		// A login page or redirected origin is never an authorization decision.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func postJSON(ctx context.Context, client *http.Client, endpoint, token string, payload any) (*http.Response, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("User-Agent", "ScreenGate-Client/"+clientVersion)
	result, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	if result.StatusCode != http.StatusOK {
		result.Body.Close()
		return nil, httpStatusError{status: result.StatusCode}
	}
	return result, nil
}

func postHeartbeat(ctx context.Context, client *http.Client, endpoint, token string, report heartbeat) (response, error) {
	// Send measured intervals and their saved quota snapshot. Legacy activity
	// counters stay on disk; the server computes the shared balance from usage.
	payload := struct {
		SessionDiagnostics   *sessiondiag.Report `json:"session_diagnostics,omitempty"`
		DeviceID             string              `json:"device_id"`
		User                 string              `json:"user"`
		HeartbeatID          string              `json:"heartbeat_id"`
		Locked               bool                `json:"locked"`
		ClientVersion        string              `json:"client_version"`
		Usage                *usageBatch         `json:"usage,omitempty"`
		SupportsWeekdayStart bool                `json:"supports_weekday_start"`
	}{report.SessionDiagnostics, report.DeviceID, report.User, report.HeartbeatID, report.SessionState == "locked", clientVersion, report.Usage, true}
	httpResponse, err := postJSON(ctx, client, endpoint, token, payload)
	if err != nil {
		return response{}, err
	}
	defer httpResponse.Body.Close()
	if mediaType := strings.ToLower(strings.TrimSpace(strings.Split(httpResponse.Header.Get("Content-Type"), ";")[0])); mediaType != "application/json" {
		return response{}, errors.New("heartbeat response is not JSON")
	}
	body, err := io.ReadAll(io.LimitReader(httpResponse.Body, 16*1024+1))
	if err != nil {
		return response{}, err
	}
	if len(body) > 16*1024 {
		return response{}, errors.New("heartbeat response exceeds size limit")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	var result response
	if err := decoder.Decode(&result); err != nil {
		return response{}, fmt.Errorf("invalid heartbeat response: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return response{}, errors.New("heartbeat response contains trailing data")
	}
	if result.Action != "allow" && result.Action != "lock" {
		return response{}, errors.New("unknown server action")
	}
	if report.Usage != nil && result.UsageAck != report.Usage.ID {
		return response{}, errors.New("server did not acknowledge the usage batch")
	}
	if report.Usage != nil {
		if _, err := time.Parse("2006-01-02", result.PolicyDate); err != nil {
			return response{}, errors.New("usage acknowledgement has no valid policy date")
		}
	}
	if result.RemainingSeconds < 0 || result.QuotaSeconds < 0 || result.PolicyVersion < 0 || result.LeaseSeconds < 0 {
		return response{}, errors.New("server returned a negative authorization value")
	}
	if result.Policy != nil {
		if err := result.Policy.Validate(); err != nil {
			return response{}, fmt.Errorf("invalid offline policy: %w", err)
		}
		if result.ServerTime.IsZero() || result.Timezone == "" {
			return response{}, errors.New("offline policy requires server time and timezone")
		}
		location := time.FixedZone("server", 0)
		if result.Timezone == "Local" {
			_, offset := result.ServerTime.Zone()
			location = time.FixedZone("server", offset)
		} else {
			var err error
			location, err = time.LoadLocation(result.Timezone)
			if err != nil {
				return response{}, errors.New("unknown policy timezone")
			}
		}
		at := result.ServerTime.In(location)
		if result.PolicyDate != at.Format("2006-01-02") || result.Policy.BonusDate != result.PolicyDate || result.QuotaSeconds != result.Policy.QuotaAt(at) {
			return response{}, errors.New("offline policy does not match the server decision")
		}
		action, reason := "allow", "allowed"
		_, hardReason := result.Policy.HardStart(at)
		switch {
		case hardReason != "":
			action, reason = "lock", hardReason
		case result.Policy.Paused:
			action, reason = "lock", "paused"
		case !result.Policy.Allows(at):
			action, reason = "lock", "schedule"
		case !result.Policy.UnlimitedAt(at) && result.RemainingSeconds == 0:
			action, reason = "lock", "quota"
		}
		if result.Action != action || result.Reason != reason {
			return response{}, errors.New("offline policy contradicts the server action")
		}
	}
	if result.Action == "allow" && (result.LeaseSeconds == 0 || (result.QuotaSeconds > 0 && result.RemainingSeconds == 0)) {
		return response{}, errors.New("allow response has no usable authorization lease")
	}
	return result, nil
}

func postEvent(ctx context.Context, client *http.Client, endpoint, token string, event focusEvent) error {
	result, err := postJSON(ctx, client, endpoint, token, event)
	if err != nil {
		return err
	}
	defer result.Body.Close()
	_, err = io.Copy(io.Discard, io.LimitReader(result.Body, 4096))
	return err
}
