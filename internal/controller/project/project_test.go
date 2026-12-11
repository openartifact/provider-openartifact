// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package project

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/openartifact/openartifact/pkg/declarative"

	"github.com/openartifact/provider-openartifact/apis/registry/v1alpha1"
	"github.com/openartifact/provider-openartifact/internal/controller/generic/generictest"
)

func ptr[T any](v T) *T { return &v }

func newCR() *v1alpha1.Project {
	cr := &v1alpha1.Project{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns"}}
	cr.Spec.ForProvider = v1alpha1.ProjectParameters{
		DisplayName:      ptr("Platform"),
		AllowedFormats:   []string{"maven", "npm"},
		AllowedRepoTypes: []string{"hosted", "proxy"},
		MaxRepositories:  ptr(int64(0)),
		Members: []v1alpha1.ProjectMember{
			{Username: "alice", Role: "owner"},
			// References are resolved by Crossplane into Username; they never reach the server.
			{Username: "ci-bot", Role: "developer", ServiceAccountRef: &xpv2.NamespacedReference{Name: "ci-bot"}},
		},
		Groups: []v1alpha1.ProjectGroup{
			{Group: "release-engineers", Role: "maintainer", GroupRef: &xpv2.NamespacedReference{Name: "release-engineers"}},
		},
	}

	return cr
}

func TestProjectLifecycle(t *testing.T) {
	t.Parallel()

	generictest.Lifecycle(t, Adapter{}, fake.NewClientBuilder().Build(),
		newCR,
		func(cr *v1alpha1.Project) string { return cr.Status.AtProvider.ID },
		generictest.Want{Kind: declarative.KindProject, Name: "demo", Spec: map[string]any{
			"display_name":       "Platform",
			"allowed_formats":    []string{"maven", "npm"},
			"allowed_repo_types": []string{"hosted", "proxy"},
			"max_repositories":   0,
			"members": []any{
				map[string]any{"username": "alice", "role": "owner"},
				map[string]any{"username": "ci-bot", "role": "developer"},
			},
			"groups": []any{map[string]any{"group": "release-engineers", "role": "maintainer"}},
		}},
	)
}
