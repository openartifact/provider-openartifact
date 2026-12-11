// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package generic

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/openartifact/provider-openartifact/apis"
	access "github.com/openartifact/provider-openartifact/apis/access/v1alpha1"
	"github.com/openartifact/provider-openartifact/apis/v1alpha1"
)

func TestProviderConfigSpecFollowsTheReference(t *testing.T) {
	t.Parallel()

	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	if err := apis.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		&v1alpha1.ProviderConfig{ObjectMeta: metav1.ObjectMeta{Name: "pc", Namespace: "ns"}, Spec: v1alpha1.ProviderConfigSpec{Endpoint: "http://namespaced"}},
		&v1alpha1.ClusterProviderConfig{ObjectMeta: metav1.ObjectMeta{Name: "cpc"}, Spec: v1alpha1.ProviderConfigSpec{Endpoint: "http://cluster"}},
	).Build()

	c := &Connector[*access.ServiceAccount]{Kube: kube}

	tests := map[string]struct {
		ref  *xpv2.ProviderConfigReference
		want string
		fail bool
	}{
		"namespaced config":       {ref: &xpv2.ProviderConfigReference{Kind: "ProviderConfig", Name: "pc"}, want: "http://namespaced"},
		"cluster config":          {ref: &xpv2.ProviderConfigReference{Kind: "ClusterProviderConfig", Name: "cpc"}, want: "http://cluster"},
		"missing config":          {ref: &xpv2.ProviderConfigReference{Kind: "ProviderConfig", Name: "nope"}, fail: true},
		"unsupported kind":        {ref: &xpv2.ProviderConfigReference{Kind: "Other", Name: "pc"}, fail: true},
		"no providerConfigRef":    {fail: true},
		"cluster config by ns pc": {ref: &xpv2.ProviderConfigReference{Kind: "ProviderConfig", Name: "cpc"}, fail: true},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cr := &access.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "x", Namespace: "ns"}}
			cr.Spec.ProviderConfigReference = tc.ref

			spec, err := c.providerConfigSpec(context.Background(), cr)
			if tc.fail {
				if err == nil {
					t.Fatalf("providerConfigSpec = %+v, want an error", spec)
				}

				return
			}

			if err != nil || spec.Endpoint != tc.want {
				t.Fatalf("providerConfigSpec = %+v, %v; want endpoint %s", spec, err, tc.want)
			}
		})
	}
}
