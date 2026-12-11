// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package controller registers the controllers of the provider.
package controller

import (
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"

	"github.com/openartifact/provider-openartifact/internal/controller/config"
	"github.com/openartifact/provider-openartifact/internal/controller/group"
	"github.com/openartifact/provider-openartifact/internal/controller/oidctrustpolicy"
	"github.com/openartifact/provider-openartifact/internal/controller/permissiontarget"
	"github.com/openartifact/provider-openartifact/internal/controller/project"
	"github.com/openartifact/provider-openartifact/internal/controller/repository"
	"github.com/openartifact/provider-openartifact/internal/controller/serviceaccount"
	"github.com/openartifact/provider-openartifact/internal/controller/ssoprovider"
	"github.com/openartifact/provider-openartifact/internal/controller/webhook"
)

// SetupGated creates all controllers with safe-start support and adds them to
// the supplied manager.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	for _, setup := range []func(ctrl.Manager, controller.Options) error{
		config.Setup,
		repository.SetupGated,
		serviceaccount.SetupGated,
		group.SetupGated,
		permissiontarget.SetupGated,
		webhook.SetupGated,
		ssoprovider.SetupGated,
		project.SetupGated,
		oidctrustpolicy.SetupGated,
	} {
		if err := setup(mgr, o); err != nil {
			return err
		}
	}

	return nil
}
