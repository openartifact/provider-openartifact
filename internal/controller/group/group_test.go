// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package group

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/openartifact/openartifact/pkg/declarative"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/openartifact/provider-openartifact/apis/access/v1alpha1"
	"github.com/openartifact/provider-openartifact/internal/controller/generic/generictest"
)

func newCR() *v1alpha1.Group {
	cr := &v1alpha1.Group{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns"}}
	desc := "Release engineers"
	cr.Spec.ForProvider = v1alpha1.GroupParameters{
		Description: &desc,
		Members:     []string{"alice", "ci-bot"},
		// References are resolved by Crossplane into Members; they never reach the server.
		ServiceAccountRefs: []xpv2.NamespacedReference{{Name: "ci-bot"}},
	}

	return cr
}

func TestGroupLifecycle(t *testing.T) {
	t.Parallel()

	generictest.Lifecycle(t, Adapter{}, fake.NewClientBuilder().Build(),
		newCR,
		func(cr *v1alpha1.Group) string { return cr.Status.AtProvider.ID },
		generictest.Want{Kind: declarative.KindGroup, Name: "demo", Spec: map[string]any{"description": "Release engineers", "members": []string{"alice", "ci-bot"}}},
	)
}
