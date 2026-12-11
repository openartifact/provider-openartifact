// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package v1alpha1

import (
	"context"
	"reflect"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
)

func newScheme(t *testing.T) *runtime.Scheme {
	t.Helper()

	s := runtime.NewScheme()
	if err := SchemeBuilder.AddToScheme(s); err != nil {
		t.Fatal(err)
	}

	return s
}

func serviceAccount(name, external string, labels map[string]string) *ServiceAccount {
	sa := &ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "ns", Labels: labels}}
	meta.SetExternalName(sa, external)

	return sa
}

func TestGroupMembersResolveToServiceAccountNames(t *testing.T) {
	t.Parallel()

	kube := fake.NewClientBuilder().WithScheme(newScheme(t)).WithObjects(
		serviceAccount("ci", "ci-bot", nil),
		serviceAccount("release", "release-bot", map[string]string{"team": "release"}),
		serviceAccount("other", "other-bot", map[string]string{"team": "ops"}),
	).Build()

	g := &Group{ObjectMeta: metav1.ObjectMeta{Name: "g", Namespace: "ns"}}
	g.Spec.ForProvider.Members = nil
	g.Spec.ForProvider.ServiceAccountRefs = []xpv2.NamespacedReference{{Name: "ci"}}

	if err := g.ResolveReferences(context.Background(), kube); err != nil {
		t.Fatal(err)
	}

	if want := []string{"ci-bot"}; !reflect.DeepEqual(g.Spec.ForProvider.Members, want) {
		t.Errorf("members = %v, want %v: a reference resolves to the external name, not the object name", g.Spec.ForProvider.Members, want)
	}

	sel := &Group{ObjectMeta: metav1.ObjectMeta{Name: "s", Namespace: "ns"}}
	sel.Spec.ForProvider.ServiceAccountSelector = &xpv2.NamespacedSelector{MatchLabels: map[string]string{"team": "release"}}

	if err := sel.ResolveReferences(context.Background(), kube); err != nil {
		t.Fatal(err)
	}

	if want := []string{"release-bot"}; !reflect.DeepEqual(sel.Spec.ForProvider.Members, want) {
		t.Errorf("members from selector = %v, want %v", sel.Spec.ForProvider.Members, want)
	}
}

func TestPermissionTargetAssignmentsResolve(t *testing.T) {
	t.Parallel()

	group := &Group{ObjectMeta: metav1.ObjectMeta{Name: "release", Namespace: "ns"}}
	meta.SetExternalName(group, "release-engineers")

	kube := fake.NewClientBuilder().WithScheme(newScheme(t)).WithObjects(serviceAccount("ci", "ci-bot", nil), group).Build()

	pt := &PermissionTarget{ObjectMeta: metav1.ObjectMeta{Name: "pt", Namespace: "ns"}}
	pt.Spec.ForProvider.Assignments = &Assignments{
		ServiceAccountRefs: []xpv2.NamespacedReference{{Name: "ci"}},
		GroupRefs:          []xpv2.NamespacedReference{{Name: "release"}},
	}

	if err := pt.ResolveReferences(context.Background(), kube); err != nil {
		t.Fatal(err)
	}

	a := pt.Spec.ForProvider.Assignments
	if !reflect.DeepEqual(a.Users, []string{"ci-bot"}) || !reflect.DeepEqual(a.Groups, []string{"release-engineers"}) {
		t.Errorf("assignments = users %v groups %v, want [ci-bot] and [release-engineers]", a.Users, a.Groups)
	}
}

func TestMissingReferenceIsAnError(t *testing.T) {
	t.Parallel()

	g := &Group{ObjectMeta: metav1.ObjectMeta{Name: "g", Namespace: "ns"}}
	g.Spec.ForProvider.ServiceAccountRefs = []xpv2.NamespacedReference{{Name: "ghost"}}

	if err := g.ResolveReferences(context.Background(), fake.NewClientBuilder().WithScheme(newScheme(t)).Build()); err == nil {
		t.Fatal("ResolveReferences succeeded for a ServiceAccount that does not exist")
	}
}
