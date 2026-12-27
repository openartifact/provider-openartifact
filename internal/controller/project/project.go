// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package project reconciles Project managed resources.
package project

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"

	"github.com/openartifact/openartifact/pkg/declarative"

	"github.com/openartifact/provider-openartifact/apis/registry/v1alpha1"
	"github.com/openartifact/provider-openartifact/internal/controller/generic"
)

// Kind describes the Project controller.
func Kind() generic.Kind[*v1alpha1.Project] {
	return generic.Kind[*v1alpha1.Project]{
		GVK:     v1alpha1.ProjectGroupVersionKind,
		GK:      v1alpha1.ProjectGroupVersionKind.GroupKind(),
		New:     func() *v1alpha1.Project { return &v1alpha1.Project{} },
		List:    func() resource.ManagedList { return &v1alpha1.ProjectList{} },
		Adapter: Adapter{},
	}
}

// SetupGated adds the Project controller with safe-start support.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	return generic.SetupGated(mgr, o, Kind())
}

// Setup adds the Project controller.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	return generic.Setup(mgr, o, Kind())
}

// Adapter maps a Project to its openartifact.io/v1 manifest.
type Adapter struct{}

// Desired implements generic.Adapter.
func (Adapter) Desired(cr *v1alpha1.Project, name string) (generic.Desired, error) {
	spec, err := generic.Spec(&cr.Spec.ForProvider)
	if err != nil {
		return generic.Desired{}, err
	}

	// References resolve into username and group before they get here.
	generic.DropIn(spec, "members", "service_account_ref", "service_account_selector")
	generic.DropIn(spec, "groups", "group_ref", "group_selector")

	return generic.Desired{Kind: declarative.KindProject, Name: name, Spec: spec}, nil
}

// SetID implements generic.Adapter.
func (Adapter) SetID(cr *v1alpha1.Project, id string) { cr.Status.AtProvider.ID = id }

// projectsPath is the endpoint that creates a project.
const projectsPath = "/api/v1/projects"

// ExplainCreate implements generic.CreateExplainer. The server answers 404 when
// the owner of the new project is not a human user, which is what a service
// account's token runs into when members names no owner. A 404 of a later step,
// such as adding a member that does not exist, has another path.
func (Adapter) ExplainCreate(err error) error {
	var api *declarative.APIError
	if !errors.As(err, &api) || api.Status != http.StatusNotFound || api.Path != projectsPath {
		return err
	}

	return errors.Wrap(err, "the owner of a project must be an existing human user, not a service account: "+
		"it is the first entry of members with the role owner, or the user of the provider's token when members is not set; "+
		"naming another user as owner needs a global administrator's token")
}

// maxNamed bounds how many repository names an error message lists.
const maxNamed = 10

// ExplainDelete implements generic.DeleteExplainer. The server refuses to
// delete a project that still owns repositories, and it counts the ones in its
// trash, which a deleted Repository resource leaves behind unless it asked to
// be purged (purge_on_delete). The refusal does not say which repositories are
// meant, so name them.
func (Adapter) ExplainDelete(ctx context.Context, api declarative.API, name string, err error) error {
	if !declarative.IsStatus(err, http.StatusConflict) {
		return err
	}

	var live struct {
		Repositories []struct {
			Name string `json:"name"`
		} `json:"repositories"`
		Total int `json:"total"`
	}

	if declarative.GetJSON(ctx, api, projectsPath+"/"+declarative.PathEscape(name)+"/repositories?limit=100", &live) == nil && live.Total > 0 {
		names := make([]string, len(live.Repositories))
		for i, r := range live.Repositories {
			names[i] = r.Name
		}

		return errors.Errorf("project %q still owns %d repositories (%s): delete their Repository resources first: %w",
			name, live.Total, listed(names, live.Total), err)
	}

	// The server does not say which project a trashed repository belonged to,
	// so list the trash: the blockers are among it.
	var trash struct {
		Items []struct {
			Repository string `json:"repository"`
		} `json:"items"`
		Total int `json:"total"`
	}

	if declarative.GetJSON(ctx, api, "/api/v1/trash?kind=repository&limit=200", &trash) != nil || trash.Total == 0 {
		return err
	}

	names := make([]string, len(trash.Items))
	for i, it := range trash.Items {
		names[i] = it.Repository
	}

	return errors.Errorf("project %q still owns repositories in the server's trash, which the server does not attribute to a project; "+
		"the trash holds %s. Purge them (set purge_on_delete on their Repository resources before deleting them, or "+
		"DELETE /api/v1/trash/repository/<id>) or restore them: %w",
		name, listed(names, trash.Total), err)
}

// listed renders up to maxNamed names out of total.
func listed(names []string, total int) string {
	if len(names) > maxNamed {
		names = names[:maxNamed]
	}

	s := strings.Join(names, ", ")
	if total > len(names) {
		s += fmt.Sprintf(" and %d more", total-len(names))
	}

	return s
}
