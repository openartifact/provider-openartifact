// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package serviceaccount

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/openartifact/openartifact/pkg/declarative"

	"github.com/openartifact/provider-openartifact/apis/access/v1alpha1"
	"github.com/openartifact/provider-openartifact/internal/controller/generic/generictest"
)

func newCR() *v1alpha1.ServiceAccount {
	cr := &v1alpha1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns"}}
	desc := "CI pipelines"
	disabled := true
	cr.Spec.ForProvider = v1alpha1.ServiceAccountParameters{Description: &desc, Disabled: &disabled}

	return cr
}

func TestServiceAccountLifecycle(t *testing.T) {
	t.Parallel()

	generictest.Lifecycle(t, Adapter{}, fake.NewClientBuilder().Build(),
		newCR,
		func(cr *v1alpha1.ServiceAccount) string { return cr.Status.AtProvider.ID },
		generictest.Want{Kind: declarative.KindServiceAccount, Name: "demo", Spec: map[string]any{"description": "CI pipelines", "disabled": true}},
	)
}
