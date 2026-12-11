// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package clients builds the OpenArtifact API client of a ProviderConfig.
package clients

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
)

const (
	// exchangePath is the unauthenticated OIDC token exchange endpoint.
	exchangePath = "/api/v1/auth/oidc/exchange"

	// refreshSkew renews a token this long before it expires so a request in
	// flight never carries an expired one.
	refreshSkew = 30 * time.Second

	// fallbackTTL applies when the server does not say how long a token lives.
	fallbackTTL = 5 * time.Minute

	maxExchangeBody = 1 << 20

	errReadTokenFile = "cannot read the service account token"
	errExchange      = "cannot exchange the service account token"
)

// oidcSource trades a projected service account token for an OpenArtifact token
// and keeps the result until shortly before it expires. It is safe for
// concurrent use.
type oidcSource struct {
	endpoint  string
	policy    string
	tokenFile string
	http      *http.Client
	now       func() time.Time

	mu      sync.Mutex
	token   string
	expires time.Time
}

type exchangeRequest struct {
	Token  string `json:"token"`
	Policy string `json:"policy,omitempty"`
}

type exchangeResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
	ExpiresAt   string `json:"expires_at"`
}

// Token returns a valid OpenArtifact token, exchanging a fresh one when the
// cached token is missing or about to expire.
func (s *oidcSource) Token(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.token != "" && s.now().Add(refreshSkew).Before(s.expires) {
		return s.token, nil
	}

	out, err := s.exchange(ctx)
	if err != nil {
		return "", err
	}

	s.token = out.AccessToken
	s.expires = s.expiry(out)

	return s.token, nil
}

// exchange trades the projected service-account token for an OpenArtifact one.
func (s *oidcSource) exchange(ctx context.Context) (exchangeResponse, error) {
	raw, err := os.ReadFile(s.tokenFile)
	if err != nil {
		return exchangeResponse{}, errors.Wrap(err, errReadTokenFile)
	}

	body, err := json.Marshal(exchangeRequest{Token: strings.TrimSpace(string(raw)), Policy: s.policy})
	if err != nil {
		return exchangeResponse{}, errors.Wrap(err, errExchange)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint+exchangePath, bytes.NewReader(body))
	if err != nil {
		return exchangeResponse{}, errors.Wrap(err, errExchange)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := s.http.Do(req)
	if err != nil {
		return exchangeResponse{}, errors.Wrap(err, errExchange)
	}

	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxExchangeBody))
	if err != nil {
		return exchangeResponse{}, errors.Wrap(err, errExchange)
	}

	if resp.StatusCode != http.StatusOK {
		return exchangeResponse{}, errors.Errorf("%s: HTTP %d: %s", errExchange, resp.StatusCode, strings.TrimSpace(string(data)))
	}

	var out exchangeResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return exchangeResponse{}, errors.Wrap(err, errExchange)
	}

	if out.AccessToken == "" {
		return exchangeResponse{}, errors.Errorf("%s: the answer has no access_token", errExchange)
	}

	return out, nil
}

// expiry is when the exchanged token stops being valid: the server's expires_at
// when it parses, else now plus expires_in, else a short fallback.
func (s *oidcSource) expiry(out exchangeResponse) time.Time {
	if t, err := time.Parse(time.RFC3339, out.ExpiresAt); err == nil {
		return t
	}

	if out.ExpiresIn > 0 {
		return s.now().Add(time.Duration(out.ExpiresIn) * time.Second)
	}

	return s.now().Add(fallbackTTL)
}

// bearerTransport sets the Authorization header from the source on every
// request.
type bearerTransport struct {
	source *oidcSource
	base   http.RoundTripper
}

func (t *bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	token, err := t.source.Token(req.Context())
	if err != nil {
		return nil, fmt.Errorf("authenticate: %w", err)
	}

	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+token)

	return t.base.RoundTrip(req)
}
