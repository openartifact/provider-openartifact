// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package repository

import (
	"context"
	"net/http"
	"slices"
	"strings"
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

func TestRepositorySettingsReachTheManifest(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		params v1alpha1.RepositoryParameters
		want   map[string]any
	}{
		"raw proxy with several upstreams": {
			params: v1alpha1.RepositoryParameters{
				Format: "raw", RepoType: "proxy", UpstreamURLs: []string{"https://nginx.org", "https://github.com"},
			},
			want: map[string]any{
				"format": "raw", "repo_type": "proxy", "upstream_urls": []any{"https://nginx.org", "https://github.com"},
			},
		},
		"group with a login challenge": {
			params: v1alpha1.RepositoryParameters{Format: "maven", RepoType: "group", LoginChallenge: ptr(true)},
			want:   map[string]any{"format": "maven", "repo_type": "group", "login_challenge": true},
		},
		"npm with full unpublish turned off": {
			params: v1alpha1.RepositoryParameters{Format: "npm", RepoType: "hosted", AllowFullUnpublish: ptr(false)},
			want:   map[string]any{"format": "npm", "repo_type": "hosted", "allow_full_unpublish": false},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			generictest.Lifecycle(t, Adapter{}, fake.NewClientBuilder().Build(),
				func() *v1alpha1.Repository {
					cr := &v1alpha1.Repository{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns"}}
					cr.Spec.ForProvider = tc.params

					return cr
				},
				func(cr *v1alpha1.Repository) string { return cr.Status.AtProvider.ID },
				generictest.Want{Kind: declarative.KindRepository, Name: "demo", Spec: tc.want},
			)
		})
	}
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

func rotationKube(password string) *fake.ClientBuilder {
	return fake.NewClientBuilder().WithObjects(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "upstream", Namespace: "ns"},
		Data:       map[string][]byte{"password": []byte(password)},
	})
}

func upToDate() *declarative.Observation {
	return &declarative.Observation{Exists: true, UpToDate: true, Live: &declarative.Live{ID: "id-1"}}
}

func TestRepositoryCreateRecordsADigestNotTheSecret(t *testing.T) {
	t.Parallel()

	cr := secretCR()
	a := &generictest.Applier{ID: "id-1"}

	if _, err := generictest.External(Adapter{}, rotationKube("s3cret").Build(), a).Create(context.Background(), cr); err != nil {
		t.Fatalf("Create: %v", err)
	}

	got := cr.Status.AtProvider.SecretDigests["upstream_password"]
	if got == "" || strings.Contains(got, "s3cret") {
		t.Errorf("digest = %q, want a digest that does not contain the secret", got)
	}
}

func TestRepositoryRotatedSecretIsDriftAndUpdateSendsIt(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cr := secretCR()

	// Applied once with the old password.
	if _, err := generictest.External(Adapter{}, rotationKube("old").Build(), &generictest.Applier{ID: "id-1"}).Create(ctx, cr); err != nil {
		t.Fatalf("Create: %v", err)
	}

	applied := cr.Status.AtProvider.SecretDigests["upstream_password"]

	// Unchanged secret: up to date.
	a := &generictest.Applier{Observation: upToDate()}

	obs, err := generictest.External(Adapter{}, rotationKube("old").Build(), a).Observe(ctx, cr)
	if err != nil || !obs.ResourceUpToDate {
		t.Fatalf("Observe with the same secret = %+v, %v; want up to date", obs, err)
	}

	// Rotated secret: the server reports nothing, the controller must.
	a = &generictest.Applier{Observation: upToDate(), ID: "id-1"}
	ext := generictest.External(Adapter{}, rotationKube("new").Build(), a)

	obs, err = ext.Observe(ctx, cr)
	if err != nil || !obs.ResourceExists || obs.ResourceUpToDate || !strings.Contains(obs.Diff, "upstream_password") {
		t.Fatalf("Observe after rotation = %+v, %v; want out of date naming upstream_password", obs, err)
	}

	if _, err := ext.Update(ctx, cr); err != nil {
		t.Fatalf("Update: %v", err)
	}

	if len(a.Observed.Changes) != 1 || a.Observed.Changes[0].Path != "upstream_password" || !a.Observed.Changes[0].Secret {
		t.Errorf("update changes = %+v, want the upstream_password secret", a.Observed.Changes)
	}

	if v, ok := a.Lookup(a.Observed.Changes[0].New.(declarative.SecretRef).Env); !ok || v != "new" {
		t.Errorf("secret behind the change = %q, %v; want the rotated value", v, ok)
	}

	if now := cr.Status.AtProvider.SecretDigests["upstream_password"]; now == applied || now == "" {
		t.Errorf("digest = %q after the update, want the digest of the new value (was %q)", now, applied)
	}

	// The next reconcile is quiet again.
	a = &generictest.Applier{Observation: upToDate()}

	if obs, err := generictest.External(Adapter{}, rotationKube("new").Build(), a).Observe(ctx, cr); err != nil || !obs.ResourceUpToDate {
		t.Fatalf("Observe after the update = %+v, %v; want up to date", obs, err)
	}
}

func TestRepositoryWithoutADigestAdoptsTheCurrentSecret(t *testing.T) {
	t.Parallel()

	cr := secretCR()
	a := &generictest.Applier{Observation: upToDate()}

	obs, err := generictest.External(Adapter{}, rotationKube("s3cret").Build(), a).Observe(context.Background(), cr)
	if err != nil || !obs.ResourceUpToDate {
		t.Fatalf("Observe = %+v, %v; want up to date: nothing is known to have changed", obs, err)
	}

	if cr.Status.AtProvider.SecretDigests["upstream_password"] == "" {
		t.Error("the current secret was not recorded")
	}
}

func TestRepositoryUnsetSecretOnTheServerIsNotAdopted(t *testing.T) {
	t.Parallel()

	cr := secretCR()
	a := &generictest.Applier{Observation: &declarative.Observation{
		Exists: true, Live: &declarative.Live{ID: "id-1"},
		Changes: []declarative.Change{{Path: "upstream_password", Secret: true}},
	}}

	if _, err := generictest.External(Adapter{}, rotationKube("s3cret").Build(), a).Observe(context.Background(), cr); err != nil {
		t.Fatal(err)
	}

	if d := cr.Status.AtProvider.SecretDigests; len(d) != 0 {
		t.Errorf("digests = %v, want none: the server holds no password to adopt", d)
	}
}

func TestRepositoryUpdateAlwaysSendsTheSecret(t *testing.T) {
	t.Parallel()

	// A change to another field must carry the password too, or the server
	// drops the stored one when the proxy moves to another origin.
	live := &declarative.Observation{
		Exists: true, Live: &declarative.Live{ID: "id-1"},
		Changes: []declarative.Change{{Path: "upstream_url", New: "https://other.example.com"}},
	}
	a := &generictest.Applier{Observation: live, ID: "id-1"}
	ext := generictest.External(Adapter{}, rotationKube("s3cret").Build(), a)
	cr := secretCR()

	if _, err := ext.Observe(context.Background(), cr); err != nil {
		t.Fatal(err)
	}

	if _, err := ext.Update(context.Background(), cr); err != nil {
		t.Fatal(err)
	}

	paths := make([]string, 0, len(a.Observed.Changes))
	for _, c := range a.Observed.Changes {
		paths = append(paths, c.Path)
	}

	if !slices.Equal(paths, []string{"upstream_url", "upstream_password"}) {
		t.Errorf("update changes = %v, want the URL and the password", paths)
	}

	if len(live.Changes) != 1 {
		t.Error("the observation of Observe was modified")
	}
}

func deletedCR(purge *bool) *v1alpha1.Repository {
	cr := newCR()
	cr.Spec.ForProvider.PurgeOnDelete = purge
	cr.Status.AtProvider.ID = "repo-1"

	now := metav1.Now()
	cr.SetDeletionTimestamp(&now)

	return cr
}

func TestRepositoryPurgeOnDeleteIsNotSentToTheServer(t *testing.T) {
	t.Parallel()

	cr := newCR()
	cr.Spec.ForProvider.PurgeOnDelete = ptr(true)

	d, err := Adapter{}.Desired(cr, "demo")
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := d.Spec["purge_on_delete"]; ok {
		t.Errorf("spec = %v, want no purge_on_delete", d.Spec)
	}
}

func TestRepositoryPurgeOnDelete(t *testing.T) {
	t.Parallel()

	const purge = "DELETE /api/v1/trash/repository/repo-1"

	notFound := generictest.StatusError("DELETE", "/api/v1/trash/repository/repo-1", http.StatusNotFound)

	tests := map[string]struct {
		cr        *v1alpha1.Repository
		live      bool
		answer    error
		wantCalls []string
		wantErr   string
	}{
		"purges the trashed repository": {
			cr: deletedCR(ptr(true)), wantCalls: []string{purge},
		},
		"already gone from the trash is done": {
			cr: deletedCR(ptr(true)), answer: notFound, wantCalls: []string{purge},
		},
		"default leaves it in the trash": {
			cr: deletedCR(nil),
		},
		"explicit false leaves it in the trash": {
			cr: deletedCR(ptr(false)),
		},
		"a resource that is not deleted is never purged": {
			cr: func() *v1alpha1.Repository {
				cr := deletedCR(ptr(true))
				cr.SetDeletionTimestamp(nil)

				return cr
			}(),
		},
		"a repository that is still live is deleted first, not purged": {
			cr: deletedCR(ptr(true)), live: true,
		},
		"a resource that never got an id has nothing to purge": {
			cr: func() *v1alpha1.Repository {
				cr := deletedCR(ptr(true))
				cr.Status.AtProvider.ID = ""

				return cr
			}(),
		},
		"a token without admin rights is told so": {
			cr:     deletedCR(ptr(true)),
			answer: generictest.StatusError("DELETE", "/api/v1/trash/repository/repo-1", http.StatusForbidden), wantCalls: []string{purge},
			wantErr: "administrator",
		},
		"a server failure is retried": {
			cr:     deletedCR(ptr(true)),
			answer: generictest.StatusError("DELETE", "/api/v1/trash/repository/repo-1", http.StatusInternalServerError), wantCalls: []string{purge},
			wantErr: "cannot purge",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			a := &generictest.Applier{}
			if tc.live {
				a.Observation = &declarative.Observation{Exists: true, Live: &declarative.Live{ID: "repo-1"}}
			}

			api := &generictest.API{Handler: func(string, string) (any, error) { return nil, tc.answer }}

			obs, err := generictest.ExternalWithAPI(Adapter{}, fake.NewClientBuilder().Build(), a, api).Observe(context.Background(), tc.cr)

			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("Observe error = %v, want one containing %q", err, tc.wantErr)
				}
			} else if err != nil || obs.ResourceExists != tc.live {
				t.Fatalf("Observe = %+v, %v; want exists=%v and no error", obs, err, tc.live)
			}

			if !slices.Equal(api.Calls, tc.wantCalls) {
				t.Errorf("API calls = %v, want %v", api.Calls, tc.wantCalls)
			}
		})
	}
}
