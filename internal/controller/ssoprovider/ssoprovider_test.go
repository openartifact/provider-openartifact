// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package ssoprovider

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/openartifact/openartifact/pkg/declarative"

	"github.com/openartifact/provider-openartifact/apis/access/v1alpha1"
	"github.com/openartifact/provider-openartifact/internal/controller/generic/generictest"
)

func ptr[T any](v T) *T { return &v }

func secretRef() *xpv2.LocalSecretKeySelector {
	return &xpv2.LocalSecretKeySelector{
		LocalSecretReference: xpv2.LocalSecretReference{Name: "okta"},
		Key:                  "client-secret",
	}
}

func newCR() *v1alpha1.SSOProvider {
	cr := &v1alpha1.SSOProvider{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns"}}
	cr.Spec.ForProvider = v1alpha1.SSOProviderParameters{
		Kind:        "oidc",
		DisplayName: "Okta",
		OIDCConfig: &v1alpha1.SSOOIDCConfig{
			Issuer:                ptr("https://example.okta.com"),
			ClientID:              ptr("openartifact"),
			ClientSecretSecretRef: secretRef(),
			Scopes:                []string{"openid", "email"},
		},
		GroupMapping:       map[string]string{"Engineering": "developers"},
		AutoProvisionUsers: ptr(true),
	}

	return cr
}

func TestSSOProviderLifecycle(t *testing.T) {
	t.Parallel()

	kube := fake.NewClientBuilder().WithObjects(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "okta", Namespace: "ns"},
		Data:       map[string][]byte{"client-secret": []byte("s3cret")},
	}).Build()

	generictest.Lifecycle(t, Adapter{}, kube,
		newCR,
		func(cr *v1alpha1.SSOProvider) string { return cr.Status.AtProvider.ID },
		generictest.Want{Kind: declarative.KindSSOProvider, Name: "demo", Spec: map[string]any{
			"kind":         "oidc",
			"display_name": "Okta",
			"oidc_config": map[string]any{
				"issuer":        "https://example.okta.com",
				"client_id":     "openartifact",
				"client_secret": declarative.SecretRef{Env: "OA_SECRET_OIDC_CONFIG_CLIENT_SECRET"},
				"scopes":        []string{"openid", "email"},
			},
			"group_mapping":        map[string]any{"Engineering": "developers"},
			"auto_provision_users": true,
		}},
	)
}

func TestSSOProviderClientSecretComesFromTheSecret(t *testing.T) {
	t.Parallel()

	kube := fake.NewClientBuilder().WithObjects(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "okta", Namespace: "ns"},
		Data:       map[string][]byte{"client-secret": []byte("s3cret")},
	}).Build()

	a := &generictest.Applier{ID: "id-1"}

	if _, err := generictest.External(Adapter{}, kube, a).Create(context.Background(), newCR()); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if v, ok := a.Lookup("OA_SECRET_OIDC_CONFIG_CLIENT_SECRET"); !ok || v != "s3cret" {
		t.Errorf("secret lookup = %q, %v; want the Secret value", v, ok)
	}

	oidc, _ := a.Calls[0].Object.Spec["oidc_config"].(map[string]any)
	if _, leaked := oidc["client_secret_secret_ref"]; leaked {
		t.Error("the Crossplane secret reference reached the manifest")
	}
}

func TestSSOProviderRotatedClientSecretIsDrift(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	kube := func(secret string) *fake.ClientBuilder {
		return fake.NewClientBuilder().WithObjects(&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "okta", Namespace: "ns"},
			Data:       map[string][]byte{"client-secret": []byte(secret)},
		})
	}

	cr := newCR()
	if _, err := generictest.External(Adapter{}, kube("old").Build(), &generictest.Applier{ID: "id-1"}).Create(ctx, cr); err != nil {
		t.Fatalf("Create: %v", err)
	}

	a := &generictest.Applier{ID: "id-1", Observation: &declarative.Observation{Exists: true, UpToDate: true, Live: &declarative.Live{ID: "id-1"}}}
	ext := generictest.External(Adapter{}, kube("new").Build(), a)

	if obs, err := ext.Observe(ctx, cr); err != nil || obs.ResourceUpToDate {
		t.Fatalf("Observe = %+v, %v; want drift for the rotated client secret", obs, err)
	}

	if _, err := ext.Update(ctx, cr); err != nil {
		t.Fatalf("Update: %v", err)
	}

	if len(a.Observed.Changes) != 1 || a.Observed.Changes[0].Path != "oidc_config.client_secret" {
		t.Errorf("update changes = %+v, want oidc_config.client_secret", a.Observed.Changes)
	}
}
