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

func TestMemberReposResolveToRepositoryNames(t *testing.T) {
	t.Parallel()

	s := runtime.NewScheme()
	if err := SchemeBuilder.AddToScheme(s); err != nil {
		t.Fatal(err)
	}

	member := func(name, external string) *Repository {
		r := &Repository{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "ns", Labels: map[string]string{"group": "libs"}}}
		meta.SetExternalName(r, external)

		return r
	}

	kube := fake.NewClientBuilder().WithScheme(s).WithObjects(member("a", "maven-hosted"), member("b", "maven-central")).Build()

	byRef := &Repository{ObjectMeta: metav1.ObjectMeta{Name: "libs", Namespace: "ns"}}
	byRef.Spec.ForProvider.MemberReposRefs = []xpv2.NamespacedReference{{Name: "a"}, {Name: "b"}}

	if err := byRef.ResolveReferences(context.Background(), kube); err != nil {
		t.Fatal(err)
	}

	if want := []string{"maven-hosted", "maven-central"}; !reflect.DeepEqual(byRef.Spec.ForProvider.MemberRepos, want) {
		t.Errorf("member_repos = %v, want %v", byRef.Spec.ForProvider.MemberRepos, want)
	}

	bySel := &Repository{ObjectMeta: metav1.ObjectMeta{Name: "libs", Namespace: "ns"}}
	bySel.Spec.ForProvider.MemberReposSelector = &xpv2.NamespacedSelector{MatchLabels: map[string]string{"group": "libs"}}

	if err := bySel.ResolveReferences(context.Background(), kube); err != nil {
		t.Fatal(err)
	}

	if len(bySel.Spec.ForProvider.MemberRepos) != 2 {
		t.Errorf("selector resolved %v, want both repositories", bySel.Spec.ForProvider.MemberRepos)
	}

	// A value that is already set is kept: references only fill empty fields.
	set := &Repository{ObjectMeta: metav1.ObjectMeta{Name: "libs", Namespace: "ns"}}
	set.Spec.ForProvider.MemberRepos = []string{"explicit"}
	set.Spec.ForProvider.MemberReposRefs = []xpv2.NamespacedReference{{Name: "a"}}

	if err := set.ResolveReferences(context.Background(), kube); err != nil {
		t.Fatal(err)
	}

	if want := []string{"explicit"}; !reflect.DeepEqual(set.Spec.ForProvider.MemberRepos, want) {
		t.Errorf("member_repos = %v, want %v", set.Spec.ForProvider.MemberRepos, want)
	}
}
