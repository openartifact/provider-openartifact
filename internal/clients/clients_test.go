// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package clients

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/openartifact/provider-openartifact/apis/v1alpha1"
)

// echoServer answers GET /api/v1/ping with the Authorization header it got and
// POST /api/v1/auth/oidc/exchange with handler.
func echoServer(t *testing.T, exchange http.HandlerFunc) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/ping", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"auth": r.Header.Get("Authorization")})
	})
	if exchange != nil {
		mux.HandleFunc(exchangePath, exchange)
	}

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	return srv
}

func ping(t *testing.T, f *Factory, spec v1alpha1.ProviderConfigSpec) (string, error) {
	t.Helper()

	api, err := f.API(context.Background(), spec)
	if err != nil {
		return "", err
	}

	var out struct {
		Auth string `json:"auth"`
	}

	if err := api.Do(context.Background(), http.MethodGet, "/api/v1/ping", nil, &out); err != nil {
		return "", err
	}

	return out.Auth, nil
}

func TestSecretSourceSendsTheStoredToken(t *testing.T) {
	t.Parallel()

	srv := echoServer(t, nil)
	kube := fake.NewClientBuilder().WithObjects(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "oa", Namespace: "crossplane-system"},
		Data:       map[string][]byte{"token": []byte("oa_abc\n")},
	}).Build()

	auth, err := ping(t, NewFactory(kube), v1alpha1.ProviderConfigSpec{
		Endpoint: srv.URL + "/",
		Credentials: v1alpha1.ProviderCredentials{
			Source: xpv2.CredentialsSourceSecret,
			SecretRef: &xpv2.SecretKeySelector{
				SecretReference: xpv2.SecretReference{Name: "oa", Namespace: "crossplane-system"},
				Key:             "token",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if auth != "Bearer oa_abc" {
		t.Errorf("Authorization = %q, want the trimmed token", auth)
	}
}

func TestMisconfiguredCredentialsAreRejected(t *testing.T) {
	t.Parallel()

	f := NewFactory(fake.NewClientBuilder().WithObjects(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "empty", Namespace: "ns"},
		Data:       map[string][]byte{"token": []byte("  \n")},
	}).Build())

	tests := map[string]v1alpha1.ProviderCredentials{
		"secret without secretRef": {Source: xpv2.CredentialsSourceSecret},
		"oidc without oidc":        {Source: v1alpha1.CredentialsSourceOIDC},
		"unknown source":           {Source: "Environment"},
		"empty token": {Source: xpv2.CredentialsSourceSecret, SecretRef: &xpv2.SecretKeySelector{
			SecretReference: xpv2.SecretReference{Name: "empty", Namespace: "ns"}, Key: "token",
		}},
	}

	for name, cd := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if _, err := f.API(context.Background(), v1alpha1.ProviderConfigSpec{Endpoint: "http://x", Credentials: cd}); err == nil {
				t.Fatal("API accepted the credentials")
			}
		})
	}
}

func writeToken(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func oidcSpec(url, file, policy string) v1alpha1.ProviderConfigSpec {
	return v1alpha1.ProviderConfigSpec{
		Endpoint: url,
		Credentials: v1alpha1.ProviderCredentials{
			Source: v1alpha1.CredentialsSourceOIDC,
			OIDC:   &v1alpha1.OIDCCredentials{Policy: policy, TokenFile: file},
		},
	}
}

func TestOIDCExchangesTheProjectedTokenOnceAndReusesIt(t *testing.T) {
	t.Parallel()

	var exchanges atomic.Int32

	var gotBody exchangeRequest

	srv := echoServer(t, func(w http.ResponseWriter, r *http.Request) {
		exchanges.Add(1)

		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(exchangeResponse{AccessToken: "oa_exchanged", ExpiresIn: 900})
	})

	f := NewFactory(nil)
	spec := oidcSpec(srv.URL, writeToken(t, "jwt-from-kubelet\n"), "crossplane")

	for range 3 {
		auth, err := ping(t, f, spec)
		if err != nil {
			t.Fatal(err)
		}

		if auth != "Bearer oa_exchanged" {
			t.Fatalf("Authorization = %q, want the exchanged token", auth)
		}
	}

	if n := exchanges.Load(); n != 1 {
		t.Errorf("exchanges = %d, want 1: the token must be cached until it expires", n)
	}

	if gotBody.Token != "jwt-from-kubelet" || gotBody.Policy != "crossplane" {
		t.Errorf("exchange body = %+v, want the trimmed projected token and the policy", gotBody)
	}
}

func TestOIDCRenewsAnExpiringToken(t *testing.T) {
	t.Parallel()

	var exchanges atomic.Int32

	srv := echoServer(t, func(w http.ResponseWriter, _ *http.Request) {
		n := exchanges.Add(1)

		_ = json.NewEncoder(w).Encode(exchangeResponse{AccessToken: fmt.Sprintf("oa_%d", n), ExpiresIn: 60})
	})

	f := NewFactory(nil)
	file := writeToken(t, "jwt")
	spec := oidcSpec(srv.URL, file, "")

	now := time.Now()
	src := f.oidcSource(srv.URL, spec.Credentials.OIDC)
	src.now = func() time.Time { return now }

	first, err := ping(t, f, spec)
	if err != nil || first != "Bearer oa_1" {
		t.Fatalf("first = %q, %v", first, err)
	}

	// Within the refresh skew of the 60 s lifetime the token is renewed.
	now = now.Add(45 * time.Second)

	second, err := ping(t, f, spec)
	if err != nil || second != "Bearer oa_2" {
		t.Fatalf("second = %q, %v; want a renewed token", second, err)
	}
}

func TestOIDCExchangeFailuresAreSurfaced(t *testing.T) {
	t.Parallel()

	srv := echoServer(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":"no trust policy matches this token"}`, http.StatusForbidden)
	})

	_, err := ping(t, NewFactory(nil), oidcSpec(srv.URL, writeToken(t, "jwt"), ""))
	if err == nil || !strings.Contains(err.Error(), "403") || !strings.Contains(err.Error(), "no trust policy") {
		t.Fatalf("error = %v, want the 403 and the server's reason", err)
	}

	if _, err := ping(t, NewFactory(nil), oidcSpec(srv.URL, filepath.Join(t.TempDir(), "missing"), "")); err == nil ||
		!strings.Contains(err.Error(), errReadTokenFile) {
		t.Fatalf("error = %v, want the unreadable token file", err)
	}
}

func TestOIDCSourcesAreSharedPerConfig(t *testing.T) {
	t.Parallel()

	f := NewFactory(nil)
	a := &v1alpha1.OIDCCredentials{Policy: "p", TokenFile: "/t"}

	if f.oidcSource("http://x", a) != f.oidcSource("http://x", &v1alpha1.OIDCCredentials{Policy: "p", TokenFile: "/t"}) {
		t.Error("equal configs must share one token source")
	}

	if f.oidcSource("http://x", a) == f.oidcSource("http://x", &v1alpha1.OIDCCredentials{Policy: "q", TokenFile: "/t"}) {
		t.Error("different policies must not share a token")
	}

	if f.oidcSource("http://x", &v1alpha1.OIDCCredentials{}).tokenFile != v1alpha1.DefaultOIDCTokenFile {
		t.Error("an empty tokenFile must default to the projected token path")
	}
}
