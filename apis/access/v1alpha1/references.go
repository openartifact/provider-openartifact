// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package v1alpha1

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reference"
)

// ResolveReferences of this Group.
func (mg *Group) ResolveReferences(ctx context.Context, c client.Reader) error {
	p := &mg.Spec.ForProvider

	rsp, err := reference.NewAPINamespacedResolver(c, mg).ResolveMultiple(ctx, reference.MultiNamespacedResolutionRequest{
		CurrentValues: p.Members,
		References:    p.ServiceAccountRefs,
		Selector:      p.ServiceAccountSelector,
		To:            reference.To{Managed: &ServiceAccount{}, List: &ServiceAccountList{}},
		Extract:       reference.ExternalName(),
		Namespace:     mg.GetNamespace(),
	})
	if err != nil {
		return errors.Wrap(err, "members")
	}

	p.Members = rsp.ResolvedValues
	p.ServiceAccountRefs = rsp.ResolvedReferences

	return nil
}

// ResolveReferences of this PermissionTarget.
func (mg *PermissionTarget) ResolveReferences(ctx context.Context, c client.Reader) error {
	a := mg.Spec.ForProvider.Assignments
	if a == nil {
		return nil
	}

	rsp, err := reference.NewAPINamespacedResolver(c, mg).ResolveMultiple(ctx, reference.MultiNamespacedResolutionRequest{
		CurrentValues: a.Users,
		References:    a.ServiceAccountRefs,
		Selector:      a.ServiceAccountSelector,
		To:            reference.To{Managed: &ServiceAccount{}, List: &ServiceAccountList{}},
		Extract:       reference.ExternalName(),
		Namespace:     mg.GetNamespace(),
	})
	if err != nil {
		return errors.Wrap(err, "assignments.users")
	}

	a.Users = rsp.ResolvedValues
	a.ServiceAccountRefs = rsp.ResolvedReferences

	rsp, err = reference.NewAPINamespacedResolver(c, mg).ResolveMultiple(ctx, reference.MultiNamespacedResolutionRequest{
		CurrentValues: a.Groups,
		References:    a.GroupRefs,
		Selector:      a.GroupSelector,
		To:            reference.To{Managed: &Group{}, List: &GroupList{}},
		Extract:       reference.ExternalName(),
		Namespace:     mg.GetNamespace(),
	})
	if err != nil {
		return errors.Wrap(err, "assignments.groups")
	}

	a.Groups = rsp.ResolvedValues
	a.GroupRefs = rsp.ResolvedReferences

	return nil
}

// ResolveReferences of this OIDCTrustPolicy.
func (mg *OIDCTrustPolicy) ResolveReferences(ctx context.Context, c client.Reader) error {
	p := &mg.Spec.ForProvider

	rsp, err := reference.NewAPINamespacedResolver(c, mg).Resolve(ctx, reference.NamespacedResolutionRequest{
		CurrentValue: p.ServiceAccount,
		Reference:    p.ServiceAccountRef,
		Selector:     p.ServiceAccountSelector,
		To:           reference.To{Managed: &ServiceAccount{}, List: &ServiceAccountList{}},
		Extract:      reference.ExternalName(),
		Namespace:    mg.GetNamespace(),
	})
	if err != nil {
		return errors.Wrap(err, "service_account")
	}

	p.ServiceAccount = rsp.ResolvedValue
	p.ServiceAccountRef = rsp.ResolvedReference

	return nil
}
