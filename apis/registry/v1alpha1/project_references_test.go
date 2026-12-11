// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package v1alpha1

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	accessv1alpha1 "github.com/openartifact/provider-openartifact/apis/access/v1alpha1"
)

func scheme(t *testing.T) *runtime.Scheme {
	t.Helper()

	s := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{SchemeBuilder.AddToScheme, accessv1alpha1.SchemeBuilder.AddToScheme} {
		if err := add(s); err != nil {
			t.Fatal(err)
		}
	}

	return s
}

func named(o client.Object, name, external string) {
	o.SetName(name)
	o.SetNamespace("ns")
	meta.SetExternalName(o, external)
}

func TestProjectResolvesMembersAndGroups(t *testing.T) {
	t.Parallel()

	sa := &accessv1alpha1.ServiceAccount{}
	named(sa, "bot", "ci-bot")

	grp := &accessv1alpha1.Group{}
	named(grp, "eng", "release-engineers")

	kube := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(sa, grp).Build()

	p := &Project{ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "ns"}}
	p.Spec.ForProvider.Members = []ProjectMember{
		{Username: "alice", Role: "owner"},
		{Role: "developer", ServiceAccountRef: &xpv2.NamespacedReference{Name: "bot"}},
	}
	p.Spec.ForProvider.Groups = []ProjectGroup{{Role: "viewer", GroupRef: &xpv2.NamespacedReference{Name: "eng"}}}

	if err := p.ResolveReferences(context.Background(), kube); err != nil {
		t.Fatal(err)
	}

	if got := p.Spec.ForProvider.Members[0].Username; got != "alice" {
		t.Errorf("member 0 = %q, want the plain username kept", got)
	}

	if got := p.Spec.ForProvider.Members[1].Username; got != "ci-bot" {
		t.Errorf("member 1 = %q, want the service account external name", got)
	}

	if got := p.Spec.ForProvider.Groups[0].Group; got != "release-engineers" {
		t.Errorf("group = %q, want the group external name", got)
	}
}

func TestRepositoryAndWebhookResolveTheirTargets(t *testing.T) {
	t.Parallel()

	proj := &Project{}
	named(proj, "plat", "platform")

	repo := &Repository{}
	named(repo, "maven", "maven-releases")

	kube := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(proj, repo).Build()

	r := &Repository{ObjectMeta: metav1.ObjectMeta{Name: "r", Namespace: "ns"}}
	r.Spec.ForProvider.ProjectRef = &xpv2.NamespacedReference{Name: "plat"}

	if err := r.ResolveReferences(context.Background(), kube); err != nil {
		t.Fatal(err)
	}

	if got := r.Spec.ForProvider.Project; got == nil || *got != "platform" {
		t.Errorf("project = %v, want platform", got)
	}

	w := &Webhook{ObjectMeta: metav1.ObjectMeta{Name: "w", Namespace: "ns"}}
	w.Spec.ForProvider.RepositoryRef = &xpv2.NamespacedReference{Name: "maven"}

	if err := w.ResolveReferences(context.Background(), kube); err != nil {
		t.Fatal(err)
	}

	if got := w.Spec.ForProvider.Repository; got == nil || *got != "maven-releases" {
		t.Errorf("repository = %v, want maven-releases", got)
	}

	// A global webhook has no repository and must stay that way.
	g := &Webhook{ObjectMeta: metav1.ObjectMeta{Name: "g", Namespace: "ns"}}
	if err := g.ResolveReferences(context.Background(), kube); err != nil {
		t.Fatal(err)
	}

	if g.Spec.ForProvider.Repository != nil {
		t.Errorf("repository = %q, want it unset", *g.Spec.ForProvider.Repository)
	}
}
