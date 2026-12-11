// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package v1alpha1

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reference"

	accessv1alpha1 "github.com/openartifact/provider-openartifact/apis/access/v1alpha1"
)

// ResolveReferences of this Repository.
func (mg *Repository) ResolveReferences(ctx context.Context, c client.Reader) error {
	p := &mg.Spec.ForProvider

	rsp, err := reference.NewAPINamespacedResolver(c, mg).ResolveMultiple(ctx, reference.MultiNamespacedResolutionRequest{
		CurrentValues: p.MemberRepos,
		References:    p.MemberReposRefs,
		Selector:      p.MemberReposSelector,
		To:            reference.To{Managed: &Repository{}, List: &RepositoryList{}},
		Extract:       reference.ExternalName(),
		Namespace:     mg.GetNamespace(),
	})
	if err != nil {
		return errors.Wrap(err, "member_repos")
	}

	p.MemberRepos = rsp.ResolvedValues
	p.MemberReposRefs = rsp.ResolvedReferences

	project, err := reference.NewAPINamespacedResolver(c, mg).Resolve(ctx, reference.NamespacedResolutionRequest{
		CurrentValue: deref(p.Project),
		Reference:    p.ProjectRef,
		Selector:     p.ProjectSelector,
		To:           reference.To{Managed: &Project{}, List: &ProjectList{}},
		Extract:      reference.ExternalName(),
		Namespace:    mg.GetNamespace(),
	})
	if err != nil {
		return errors.Wrap(err, "project")
	}

	p.Project = optional(project.ResolvedValue)
	p.ProjectRef = project.ResolvedReference

	return nil
}

// ResolveReferences of this Project.
func (mg *Project) ResolveReferences(ctx context.Context, c client.Reader) error {
	r := reference.NewAPINamespacedResolver(c, mg)
	p := &mg.Spec.ForProvider

	for i := range p.Members {
		m := &p.Members[i]

		rsp, err := r.Resolve(ctx, reference.NamespacedResolutionRequest{
			CurrentValue: m.Username,
			Reference:    m.ServiceAccountRef,
			Selector:     m.ServiceAccountSelector,
			To:           reference.To{Managed: &accessv1alpha1.ServiceAccount{}, List: &accessv1alpha1.ServiceAccountList{}},
			Extract:      reference.ExternalName(),
			Namespace:    mg.GetNamespace(),
		})
		if err != nil {
			return errors.Wrapf(err, "members[%d].username", i)
		}

		m.Username = rsp.ResolvedValue
		m.ServiceAccountRef = rsp.ResolvedReference
	}

	for i := range p.Groups {
		g := &p.Groups[i]

		rsp, err := r.Resolve(ctx, reference.NamespacedResolutionRequest{
			CurrentValue: g.Group,
			Reference:    g.GroupRef,
			Selector:     g.GroupSelector,
			To:           reference.To{Managed: &accessv1alpha1.Group{}, List: &accessv1alpha1.GroupList{}},
			Extract:      reference.ExternalName(),
			Namespace:    mg.GetNamespace(),
		})
		if err != nil {
			return errors.Wrapf(err, "groups[%d].group", i)
		}

		g.Group = rsp.ResolvedValue
		g.GroupRef = rsp.ResolvedReference
	}

	return nil
}

// ResolveReferences of this Webhook.
func (mg *Webhook) ResolveReferences(ctx context.Context, c client.Reader) error {
	p := &mg.Spec.ForProvider

	rsp, err := reference.NewAPINamespacedResolver(c, mg).Resolve(ctx, reference.NamespacedResolutionRequest{
		CurrentValue: deref(p.Repository),
		Reference:    p.RepositoryRef,
		Selector:     p.RepositorySelector,
		To:           reference.To{Managed: &Repository{}, List: &RepositoryList{}},
		Extract:      reference.ExternalName(),
		Namespace:    mg.GetNamespace(),
	})
	if err != nil {
		return errors.Wrap(err, "repository")
	}

	p.Repository = optional(rsp.ResolvedValue)
	p.RepositoryRef = rsp.ResolvedReference

	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}

// optional returns nil for an empty string: an unset optional field stays unset.
func optional(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}
