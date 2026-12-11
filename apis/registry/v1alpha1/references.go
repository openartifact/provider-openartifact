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

	return nil
}
