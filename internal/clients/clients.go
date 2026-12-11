// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package clients

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/openartifact/openartifact/pkg/declarative"

	"github.com/openartifact/provider-openartifact/apis/v1alpha1"
)

const (
	errGetCreds      = "cannot get credentials"
	errEmptyToken    = "the credentials Secret holds an empty token"
	errNoSecretRef   = "credentials.secretRef is required for source Secret"
	errNoOIDC        = "credentials.oidc is required for source OIDC"
	errUnknownSource = "unsupported credentials source"
)

// Factory builds API clients for provider configs. OIDC token sources are kept
// per (endpoint, policy, token file) so every managed resource on the same
// config shares one exchanged token instead of exchanging on each reconcile.
type Factory struct {
	// Kube reads credential Secrets.
	Kube client.Client

	// HTTP carries every request; nil means a client with a request timeout.
	HTTP *http.Client

	mu      sync.Mutex
	sources map[oidcKey]*oidcSource
}

type oidcKey struct{ endpoint, policy, tokenFile string }

// NewFactory returns a Factory reading Secrets with kube.
func NewFactory(kube client.Client) *Factory {
	return &Factory{Kube: kube}
}

func (f *Factory) httpClient() *http.Client {
	if f.HTTP != nil {
		return f.HTTP
	}

	return &http.Client{Timeout: 2 * time.Minute}
}

// API returns the API client for the supplied provider config spec.
func (f *Factory) API(ctx context.Context, spec v1alpha1.ProviderConfigSpec) (declarative.API, error) {
	endpoint := strings.TrimSuffix(spec.Endpoint, "/")
	cd := spec.Credentials

	switch cd.Source {
	case xpv2.CredentialsSourceSecret:
		if cd.SecretRef == nil {
			return nil, errors.New(errNoSecretRef)
		}

		data, err := resource.CommonCredentialExtractor(ctx, cd.Source, f.Kube, xpv2.CommonCredentialSelectors{SecretRef: cd.SecretRef})
		if err != nil {
			return nil, errors.Wrap(err, errGetCreds)
		}

		token := strings.TrimSpace(string(data))
		if token == "" {
			return nil, errors.New(errEmptyToken)
		}

		return declarative.NewClient(endpoint, token, f.httpClient()), nil

	case v1alpha1.CredentialsSourceOIDC:
		if cd.OIDC == nil {
			return nil, errors.New(errNoOIDC)
		}

		src := f.oidcSource(endpoint, cd.OIDC)
		hc := *f.httpClient()
		base := hc.Transport

		if base == nil {
			base = http.DefaultTransport
		}

		hc.Transport = &bearerTransport{source: src, base: base}

		return declarative.NewClient(endpoint, "", &hc), nil

	default:
		return nil, errors.Errorf("%s %q", errUnknownSource, cd.Source)
	}
}

func (f *Factory) oidcSource(endpoint string, c *v1alpha1.OIDCCredentials) *oidcSource {
	file := c.TokenFile
	if file == "" {
		file = v1alpha1.DefaultOIDCTokenFile
	}

	key := oidcKey{endpoint: endpoint, policy: c.Policy, tokenFile: file}

	f.mu.Lock()
	defer f.mu.Unlock()

	if s, ok := f.sources[key]; ok {
		return s
	}

	if f.sources == nil {
		f.sources = map[oidcKey]*oidcSource{}
	}

	s := &oidcSource{endpoint: endpoint, policy: c.Policy, tokenFile: file, http: f.httpClient(), now: time.Now}
	f.sources[key] = s

	return s
}
