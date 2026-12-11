// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package version holds the build version of the provider.
package version

// Version is the provider version, set at build time with
// -ldflags "-X github.com/openartifact/provider-openartifact/internal/version.Version=...".
var Version = "dev"
