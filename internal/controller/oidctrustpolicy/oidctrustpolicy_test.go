// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package oidctrustpolicy

import (
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/openartifact/openartifact/pkg/declarative"

	"github.com/openartifact/provider-openartifact/apis/access/v1alpha1"
	"github.com/openartifact/provider-openartifact/internal/controller/generic/generictest"
)

func ptr[T any](v T) *T { return &v }

func newCR() *v1alpha1.OIDCTrustPolicy {
	cr := &v1alpha1.OIDCTrustPolicy{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns"}}
	cr.Spec.ForProvider = v1alpha1.OIDCTrustPolicyParameters{
		Issuer:   "https://token.actions.githubusercontent.com",
		Audience: "openartifact",
		Conditions: []v1alpha1.OIDCCondition{
			{Claim: "repository", Patterns: []string{"my-org/*"}},
		},
		ServiceAccount:  "ci-bot",
		TokenTTLSeconds: ptr(int64(600)),
		TokenKind:       ptr("access"),
		Discovery: &v1alpha1.OIDCDiscovery{
			Mode: ptr("static"),
			JWKS: &apiextensionsv1.JSON{Raw: []byte(`{"keys":[]}`)},
		},
		// Crossplane resolves the reference into ServiceAccount; it never reaches the server.
		ServiceAccountRef: &xpv2.NamespacedReference{Name: "ci-bot"},
	}

	return cr
}

func TestOIDCTrustPolicyLifecycle(t *testing.T) {
	t.Parallel()

	generictest.Lifecycle(t, Adapter{}, fake.NewClientBuilder().Build(),
		newCR,
		func(cr *v1alpha1.OIDCTrustPolicy) string { return cr.Status.AtProvider.ID },
		generictest.Want{Kind: declarative.KindOIDCTrustPolicy, Name: "demo", Spec: map[string]any{
			"issuer":            "https://token.actions.githubusercontent.com",
			"audience":          "openartifact",
			"conditions":        []any{map[string]any{"claim": "repository", "patterns": []string{"my-org/*"}}},
			"service_account":   "ci-bot",
			"token_ttl_seconds": 600,
			"token_kind":        "access",
			"discovery":         map[string]any{"mode": "static", "jwks": map[string]any{"keys": []any{}}},
		}},
	)
}
