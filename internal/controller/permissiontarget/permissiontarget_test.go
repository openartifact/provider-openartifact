// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package permissiontarget

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/openartifact/openartifact/pkg/declarative"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/openartifact/provider-openartifact/apis/access/v1alpha1"
	"github.com/openartifact/provider-openartifact/internal/controller/generic/generictest"
)

func newCR() *v1alpha1.PermissionTarget {
	cr := &v1alpha1.PermissionTarget{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns"}}
	cr.Spec.ForProvider = v1alpha1.PermissionTargetParameters{
		RepositoryFilter: "libs-.*",
		PathPattern:      ".*",
		Actions:          []v1alpha1.PermissionAction{"read", "write"},
		Assignments: &v1alpha1.Assignments{
			Users:              []string{"ci-bot"},
			ServiceAccountRefs: []xpv2.NamespacedReference{{Name: "ci-bot"}},
			Groups:             []string{"release"},
		},
	}

	return cr
}

func TestPermissionTargetLifecycle(t *testing.T) {
	t.Parallel()

	generictest.Lifecycle(t, Adapter{}, fake.NewClientBuilder().Build(),
		newCR,
		func(cr *v1alpha1.PermissionTarget) string { return cr.Status.AtProvider.ID },
		generictest.Want{Kind: declarative.KindPermissionTarget, Name: "demo", Spec: map[string]any{"repository_filter": "libs-.*", "path_pattern": ".*", "actions": []string{"read", "write"}, "assignments": map[string]any{"users": []string{"ci-bot"}, "groups": []string{"release"}}}},
	)
}
