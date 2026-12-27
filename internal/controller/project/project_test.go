// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package project

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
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

func TestProjectCreateExplainsTheOwner(t *testing.T) {
	t.Parallel()

	const hint = "must be an existing human user"

	tests := map[string]struct {
		err      error
		wantHint bool
	}{
		"owner is not a human user": {generictest.StatusError("POST", "/api/v1/projects", http.StatusNotFound), true},
		"unknown member":            {generictest.StatusError("POST", "/api/v1/projects/demo/members", http.StatusNotFound), false},
		"name taken":                {generictest.StatusError("POST", "/api/v1/projects", http.StatusConflict), false},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			a := &generictest.Applier{CreateErr: tc.err}

			_, err := generictest.External(Adapter{}, fake.NewClientBuilder().Build(), a).Create(context.Background(), newCR())
			if !errors.Is(err, tc.err) {
				t.Fatalf("Create error = %v, want it to wrap %v", err, tc.err)
			}

			if got := strings.Contains(err.Error(), hint); got != tc.wantHint {
				t.Errorf("error %q: owner hint = %v, want %v", err, got, tc.wantHint)
			}
		})
	}
}

func TestProjectDeleteNamesWhatBlocksIt(t *testing.T) {
	t.Parallel()

	const (
		repos = "/api/v1/projects/demo/repositories?limit=100"
		trash = "/api/v1/trash?kind=repository&limit=200"
	)

	conflict := &declarative.APIError{Method: "DELETE", Path: "/api/v1/projects/demo", Status: http.StatusConflict, Message: "project still owns repositories"}

	tests := map[string]struct {
		deleteErr error
		answers   map[string]any
		failures  map[string]error
		want      []string // fragments of the message
		wantCalls []string
	}{
		"live repositories": {
			deleteErr: conflict,
			answers:   map[string]any{repos: map[string]any{"repositories": []any{map[string]any{"name": "a"}, map[string]any{"name": "b"}}, "total": 2}},
			want:      []string{`project "demo" still owns 2 repositories (a, b)`, "delete their Repository resources", "project still owns repositories"},
			wantCalls: []string{"GET " + repos},
		},
		"trashed repositories": {
			deleteErr: conflict,
			answers: map[string]any{
				repos: map[string]any{"repositories": []any{}, "total": 0},
				trash: map[string]any{"items": []any{map[string]any{"repository": "old-1"}, map[string]any{"repository": "old-2"}}, "total": 12},
			},
			want:      []string{"in the server's trash", "old-1, old-2 and 10 more", "purge_on_delete", "project still owns repositories"},
			wantCalls: []string{"GET " + repos, "GET " + trash},
		},
		"trash that cannot be listed keeps the server's answer": {
			deleteErr: conflict,
			answers:   map[string]any{repos: map[string]any{"repositories": []any{}, "total": 0}},
			failures:  map[string]error{trash: generictest.StatusError("GET", trash, http.StatusForbidden)},
			want:      []string{"HTTP 409"},
			wantCalls: []string{"GET " + repos, "GET " + trash},
		},
		"empty trash keeps the server's answer": {
			deleteErr: conflict,
			answers: map[string]any{
				repos: map[string]any{"repositories": []any{}, "total": 0},
				trash: map[string]any{"items": []any{}, "total": 0},
			},
			want:      []string{"HTTP 409"},
			wantCalls: []string{"GET " + repos, "GET " + trash},
		},
		"other failures are left alone": {
			deleteErr: generictest.StatusError("DELETE", "/api/v1/projects/demo", http.StatusInternalServerError),
			want:      []string{"HTTP 500"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			a := &generictest.Applier{
				Observation: &declarative.Observation{Exists: true, Live: &declarative.Live{ID: "p-1"}},
				DeleteErr:   tc.deleteErr,
			}
			api := &generictest.API{Handler: func(method, path string) (any, error) {
				if err := tc.failures[path]; err != nil {
					return nil, err
				}

				return tc.answers[path], nil
			}}

			_, err := generictest.ExternalWithAPI(Adapter{}, fake.NewClientBuilder().Build(), a, api).Delete(context.Background(), newCR())
			if err == nil {
				t.Fatal("Delete succeeded, want the failure")
			}

			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q lacks %q", err, w)
				}
			}

			if !slices.Equal(api.Calls, tc.wantCalls) {
				t.Errorf("API calls = %v, want %v", api.Calls, tc.wantCalls)
			}

			var want *declarative.APIError
			if !errors.As(tc.deleteErr, &want) || !declarative.IsStatus(err, want.Status) {
				t.Errorf("error %q no longer carries the server's status", err)
			}
		})
	}
}
