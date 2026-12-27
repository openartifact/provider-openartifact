// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
)

// Interface checks to ensure the types conform to the crossplane-runtime
// interfaces.
var (
	_ resource.ModernManaged = &Project{}
	_ resource.ManagedList   = &ProjectList{}
)

// ProjectMember grants a user or service account a role in a project.
type ProjectMember struct {
	// Username of the member, a user or a service account. Set it directly or
	// let service_account_ref / service_account_selector fill it in.
	// +optional
	Username string `json:"username,omitempty"`

	// ServiceAccountRef references a ServiceAccount that becomes the member.
	// +optional
	ServiceAccountRef *xpv2.NamespacedReference `json:"service_account_ref,omitempty"`

	// ServiceAccountSelector selects a ServiceAccount that becomes the member.
	// +optional
	ServiceAccountSelector *xpv2.NamespacedSelector `json:"service_account_selector,omitempty"`

	// +kubebuilder:validation:Enum=owner;maintainer;developer;viewer
	Role string `json:"role"`
}

// ProjectGroup grants a group a role in a project.
type ProjectGroup struct {
	// Group name. Set it directly or let group_ref / group_selector fill it in.
	// +optional
	Group string `json:"group,omitempty"`

	// GroupRef references a Group that is granted the role.
	// +optional
	GroupRef *xpv2.NamespacedReference `json:"group_ref,omitempty"`

	// GroupSelector selects a Group that is granted the role.
	// +optional
	GroupSelector *xpv2.NamespacedSelector `json:"group_selector,omitempty"`

	// +kubebuilder:validation:Enum=maintainer;developer;viewer
	Role string `json:"role"`
}

// ProjectParameters are the configurable fields of a Project. They carry the
// names of the openartifact.io/v1 Project manifest.
type ProjectParameters struct {
	// +optional
	DisplayName *string `json:"display_name,omitempty"`

	// +optional
	Description *string `json:"description,omitempty"`

	// AllowedFormats limits the formats of the project's repositories. Leave
	// it out to allow every format.
	// +kubebuilder:validation:MinItems=1
	// +optional
	AllowedFormats []string `json:"allowed_formats,omitempty"`

	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:items:Enum=hosted;proxy;group
	// +optional
	AllowedRepoTypes []string `json:"allowed_repo_types,omitempty"`

	// RepoNamePrefix is required in front of the names of the project's repositories.
	// +optional
	RepoNamePrefix *string `json:"repo_name_prefix,omitempty"`

	// +optional
	AllowPublicRepos *bool `json:"allow_public_repos,omitempty"`

	// MaxRepositories limits the repositories of the project; zero is no limit.
	// +kubebuilder:validation:Minimum=0
	// +optional
	MaxRepositories *int64 `json:"max_repositories,omitempty"`

	// +kubebuilder:validation:Minimum=0
	// +optional
	TokenMaxTTLDays *int64 `json:"token_max_ttl_days,omitempty"`

	// Members of the project. When set, the list is authoritative and must
	// contain at least one owner. The first owner listed becomes the owner of
	// a new project and must be a human user; naming one needs a global
	// administrator's token. Without members the user of the provider's token
	// becomes the owner, so a service account's token cannot create the project.
	// +optional
	Members []ProjectMember `json:"members,omitempty"`

	// Groups attached to the project. When set, the list is authoritative.
	// +optional
	Groups []ProjectGroup `json:"groups,omitempty"`
}

// ProjectObservation are the observable fields of a Project.
type ProjectObservation struct {
	// ID of the project on the server.
	ID string `json:"id,omitempty"`
}

// A ProjectSpec defines the desired state of a Project.
type ProjectSpec struct {
	xpv2.ManagedResourceSpec `json:",inline"`

	ForProvider ProjectParameters `json:"forProvider"`
}

// A ProjectStatus represents the observed state of a Project.
type ProjectStatus struct {
	xpv2.ManagedResourceStatus `json:",inline"`

	AtProvider ProjectObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true

// A Project is a project of an OpenArtifact server: a namespace that groups repositories and holds their policies and memberships.
// The external name is the project name.
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,openartifact},shortName=proj
type Project struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ProjectSpec   `json:"spec"`
	Status ProjectStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ProjectList contains a list of Project.
type ProjectList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Project `json:"items"`
}
