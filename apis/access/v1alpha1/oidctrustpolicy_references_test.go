// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package v1alpha1

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
)

func TestOIDCTrustPolicyServiceAccountResolvesToItsName(t *testing.T) {
	t.Parallel()

	kube := fake.NewClientBuilder().WithScheme(newScheme(t)).WithObjects(serviceAccount("bot", "ci-bot", nil)).Build()

	p := &OIDCTrustPolicy{ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "ns"}}
	p.Spec.ForProvider.ServiceAccountRef = &xpv2.NamespacedReference{Name: "bot"}

	if err := p.ResolveReferences(context.Background(), kube); err != nil {
		t.Fatal(err)
	}

	if got := p.Spec.ForProvider.ServiceAccount; got != "ci-bot" {
		t.Errorf("service_account = %q, want ci-bot", got)
	}
}
