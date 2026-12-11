// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package webhook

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

func newCR() *v1alpha1.Webhook {
	cr := &v1alpha1.Webhook{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns"}}
	cr.Spec.ForProvider = v1alpha1.WebhookParameters{
		URL:            "https://hooks.example.com/oa",
		Events:         []string{"artifact.uploaded", "artifact.deleted"},
		PayloadFormat:  ptr("slack"),
		MaxRetries:     ptr(int64(0)),
		TimeoutSeconds: ptr(int64(10)),
		// Crossplane resolves the reference into Repository; it never reaches the spec.
		RepositoryRef: &xpv2.NamespacedReference{Name: "maven-releases"},
	}

	return cr
}

func TestWebhookLifecycle(t *testing.T) {
	t.Parallel()

	generictest.Lifecycle(t, Adapter{}, fake.NewClientBuilder().Build(),
		newCR,
		func(cr *v1alpha1.Webhook) string { return cr.Status.AtProvider.ID },
		generictest.Want{Kind: declarative.KindWebhook, Name: "demo", Spec: map[string]any{
			"url":             "https://hooks.example.com/oa",
			"events":          []string{"artifact.uploaded", "artifact.deleted"},
			"payload_format":  "slack",
			"max_retries":     0,
			"timeout_seconds": 10,
		}},
	)
}

func TestWebhookRepositoryIsMetadataAndSecretComesFromTheSecret(t *testing.T) {
	t.Parallel()

	kube := fake.NewClientBuilder().WithObjects(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "hook", Namespace: "ns"},
		Data:       map[string][]byte{"secret": []byte("s3cret")},
	}).Build()

	cr := newCR()
	cr.Spec.ForProvider.Repository = ptr("maven-releases")
	cr.Spec.ForProvider.SecretSecretRef = &xpv2.LocalSecretKeySelector{
		LocalSecretReference: xpv2.LocalSecretReference{Name: "hook"},
		Key:                  "secret",
	}

	a := &generictest.Applier{ID: "id-1"}

	if _, err := generictest.External(Adapter{}, kube, a).Create(context.Background(), cr); err != nil {
		t.Fatalf("Create: %v", err)
	}

	obj := a.Calls[0].Object
	if got := obj.Meta["repository"]; got != "maven-releases" {
		t.Errorf("metadata.repository = %q, want maven-releases", got)
	}

	if _, leaked := obj.Spec["repository"]; leaked {
		t.Error("repository was written into the spec")
	}

	if v, ok := a.Lookup("OA_SECRET_SECRET"); !ok || v != "s3cret" {
		t.Errorf("secret lookup = %q, %v; want the Secret value", v, ok)
	}

	if _, ok := obj.Spec["secret"].(declarative.SecretRef); !ok {
		t.Errorf("spec.secret = %#v, want a secret reference and no value", obj.Spec["secret"])
	}
}
