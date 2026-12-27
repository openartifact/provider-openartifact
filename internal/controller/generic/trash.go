// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package generic

import (
	"context"
	"net/http"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"

	"github.com/openartifact/openartifact/pkg/declarative"
)

// TrashKindRepository is the trash kind of a deleted repository.
const TrashKindRepository = "repository"

// TrashPurger is implemented by the Adapter of a kind the server only moves to
// its trash when deleted and that can be asked to destroy it for good.
type TrashPurger[T any] interface {
	// TrashedObject returns the trash kind and the server id of the object to
	// purge once cr is deleted, or empty strings to leave it in the trash.
	TrashedObject(cr T) (kind, id string)
}

// CreateExplainer is implemented by the Adapter of a kind whose create the
// server can refuse for reasons the refusal does not spell out.
type CreateExplainer interface {
	// ExplainCreate returns err, or an error that explains it better.
	ExplainCreate(err error) error
}

// DeleteExplainer is implemented by the Adapter of a kind whose delete the
// server can refuse for reasons the refusal does not spell out.
type DeleteExplainer interface {
	// ExplainDelete returns err, or an error that explains it better, for the
	// failed delete of the object called name.
	ExplainDelete(ctx context.Context, api declarative.API, name string, err error) error
}

// PurgeTrashed destroys the trashed object of kind and id (DELETE
// /api/v1/trash/{kind}/{id}, which needs an administrator). An object that is
// not in the trash, because it was purged already or never reached it, is not
// an error.
func PurgeTrashed(ctx context.Context, api declarative.API, kind, id string) error {
	path := "/api/v1/trash/" + declarative.PathEscape(kind) + "/" + declarative.PathEscape(id)

	err := api.Do(ctx, http.MethodDelete, path, nil, nil)
	switch {
	case err == nil, declarative.IsStatus(err, http.StatusNotFound):
		return nil
	case declarative.IsStatus(err, http.StatusForbidden):
		return errors.Wrapf(err, "cannot purge the trashed %s %s (purge_on_delete needs an administrator token)", kind, id)
	default:
		return errors.Wrapf(err, "cannot purge the trashed %s %s", kind, id)
	}
}
