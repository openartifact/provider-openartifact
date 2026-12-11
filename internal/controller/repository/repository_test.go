// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package repository

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/openartifact/openartifact/pkg/declarative"

	"github.com/openartifact/provider-openartifact/apis/registry/v1alpha1"
	"github.com/openartifact/provider-openartifact/internal/controller/generic/generictest"
)

func ptr[T any](v T) *T { return &v }

func newCR() *v1alpha1.Repository {
	cr := &v1alpha1.Repository{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns"}}
	cr.Spec.ForProvider = v1alpha1.RepositoryParameters{
		Project:         ptr("platform"),
		Format:          "maven",
		RepoType:        "proxy",
		Description:     ptr("Maven Central"),
		UpstreamURL:     ptr("https://repo1.maven.org/maven2"),
		CacheTTLSeconds: ptr(int64(3600)),
		Quota:           &v1alpha1.RepositoryQuota{MaxSizeBytes: ptr(int64(1 << 30))},
		CleanupPolicies: []v1alpha1.CleanupPolicy{{Name: "old", KeepLastN: ptr(int64(5))}},
		// Crossplane resolves references into MemberRepos; they never reach the server.
		MemberReposRefs: []xpv2.NamespacedReference{{Name: "other"}},
	}

	return cr
}

func TestRepositoryLifecycle(t *testing.T) {
	t.Parallel()

	generictest.Lifecycle(t, Adapter{}, fake.NewClientBuilder().Build(),
		newCR,
		func(cr *v1alpha1.Repository) string { return cr.Status.AtProvider.ID },
		generictest.Want{Kind: declarative.KindRepository, Name: "demo", Spec: map[string]any{
			"project":           "platform",
			"format":            "maven",
			"repo_type":         "proxy",
			"description":       "Maven Central",
			"upstream_url":      "https://repo1.maven.org/maven2",
			"cache_ttl_seconds": 3600,
			"quota":             map[string]any{"max_size_bytes": 1 << 30},
			"cleanup_policies":  []any{map[string]any{"name": "old", "keep_last_n": 5}},
		}},
	)
}

func secretCR() *v1alpha1.Repository {
	cr := newCR()
	cr.Spec.ForProvider.UpstreamUsername = ptr("robot")
	cr.Spec.ForProvider.UpstreamPasswordSecretRef = &xpv2.LocalSecretKeySelector{
		LocalSecretReference: xpv2.LocalSecretReference{Name: "upstream"},
		Key:                  "password",
	}

	return cr
}

func TestRepositoryUpstreamPasswordComesFromTheSecret(t *testing.T) {
	t.Parallel()

	kube := fake.NewClientBuilder().WithObjects(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "upstream", Namespace: "ns"},
		Data:       map[string][]byte{"password": []byte("s3cret")},
	}).Build()

	a := &generictest.Applier{ID: "id-1"}

	if _, err := generictest.External(Adapter{}, kube, a).Create(context.Background(), secretCR()); err != nil {
		t.Fatalf("Create: %v", err)
	}

	// The manifest only names an environment variable; the value is served by
	// the lookup the applier was built with, never written into the object.
	if v, ok := a.Lookup("OA_SECRET_UPSTREAM_PASSWORD"); !ok || v != "s3cret" {
		t.Errorf("secret lookup = %q, %v; want the Secret value", v, ok)
	}

	if _, ok := a.Lookup("OA_SECRET_OTHER"); ok {
		t.Error("lookup served a name that is not a secret of the object")
	}
}

func TestRepositoryMissingSecretKeyFailsBeforeTheServerIsCalled(t *testing.T) {
	t.Parallel()

	kube := fake.NewClientBuilder().WithObjects(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "upstream", Namespace: "ns"},
		Data:       map[string][]byte{"other": []byte("x")},
	}).Build()

	a := &generictest.Applier{}

	if _, err := generictest.External(Adapter{}, kube, a).Create(context.Background(), secretCR()); err == nil {
		t.Fatal("Create succeeded without the secret key")
	}

	if len(a.Calls) != 0 {
		t.Errorf("the server was called: %v", a.Ops())
	}
}
