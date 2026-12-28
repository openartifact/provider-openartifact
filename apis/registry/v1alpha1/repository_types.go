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
	_ resource.ModernManaged = &Repository{}
	_ resource.ManagedList   = &RepositoryList{}
)

// RepositoryQuota limits the size of a repository. Zero removes a limit.
type RepositoryQuota struct {
	// +kubebuilder:validation:Minimum=0
	// +optional
	MaxSizeBytes *int64 `json:"max_size_bytes,omitempty"`

	// +kubebuilder:validation:Minimum=0
	// +optional
	MaxArtifactCount *int64 `json:"max_artifact_count,omitempty"`

	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=100
	// +optional
	WarnThresholdPercent *int64 `json:"warn_threshold_percent,omitempty"`
}

// CurationRule blocks or allows packages of a proxy repository.
type CurationRule struct {
	// +kubebuilder:validation:Enum=block;allow
	Action string `json:"action"`

	PackagePattern string `json:"package_pattern"`

	// +optional
	VersionPattern *string `json:"version_pattern,omitempty"`

	// +optional
	Reason *string `json:"reason,omitempty"`
}

// CleanupPolicy removes old artifacts of a repository.
type CleanupPolicy struct {
	Name string `json:"name"`

	// +optional
	Enabled *bool `json:"enabled,omitempty"`

	// +kubebuilder:validation:Minimum=1
	// +optional
	KeepLastN *int64 `json:"keep_last_n,omitempty"`

	// +kubebuilder:validation:Minimum=1
	// +optional
	KeepSinceDays *int64 `json:"keep_since_days,omitempty"`

	// +optional
	NamePattern *string `json:"name_pattern,omitempty"`

	// +optional
	ScheduleCron *string `json:"schedule_cron,omitempty"`
}

// RepositoryParameters are the configurable fields of a Repository. They carry
// the names of the openartifact.io/v1 Repository manifest (spec and
// metadata.project), so a manifest moves over with almost no changes. Only the
// references and the secret reference are specific to Crossplane.
type RepositoryParameters struct {
	// Project the repository belongs to (metadata.project in a manifest). Set
	// it directly or let project_ref / project_selector fill it in.
	// +optional
	Project *string `json:"project,omitempty"`

	// ProjectRef references the Project the repository belongs to.
	// +optional
	ProjectRef *xpv2.NamespacedReference `json:"project_ref,omitempty"`

	// ProjectSelector selects the Project the repository belongs to.
	// +optional
	ProjectSelector *xpv2.NamespacedSelector `json:"project_selector,omitempty"`

	// Format of the repository (maven, npm, docker, ...). It cannot change.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="format is immutable"
	Format string `json:"format"`

	// RepoType is hosted, proxy or group. It cannot change.
	// +kubebuilder:validation:Enum=hosted;proxy;group
	// +kubebuilder:default=hosted
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="repo_type is immutable"
	RepoType string `json:"repo_type,omitempty"`

	// +optional
	Description *string `json:"description,omitempty"`

	// +optional
	Public *bool `json:"public,omitempty"`

	// UpstreamURL of a proxy repository.
	// +optional
	UpstreamURL *string `json:"upstream_url,omitempty"`

	// UpstreamURLs of a raw proxy repository that serves several upstreams,
	// instead of upstream_url and without upstream credentials. Each entry is a
	// scheme and host, and the first path segment of a request is the host.
	// Needs OpenArtifact 0.33.0 or later.
	// +kubebuilder:validation:MaxItems=256
	// +listType=set
	// +optional
	UpstreamURLs []string `json:"upstream_urls,omitempty"`

	// +optional
	UpstreamUsername *string `json:"upstream_username,omitempty"`

	// UpstreamPasswordSecretRef selects the Secret key that holds the upstream
	// password (the manifest's upstream_password secretRef).
	// +optional
	UpstreamPasswordSecretRef *xpv2.LocalSecretKeySelector `json:"upstream_password_secret_ref,omitempty"`

	// +kubebuilder:validation:Minimum=1
	// +optional
	CacheTTLSeconds *int64 `json:"cache_ttl_seconds,omitempty"`

	// +kubebuilder:validation:Minimum=1
	// +optional
	NegativeCacheTTLSeconds *int64 `json:"negative_cache_ttl_seconds,omitempty"`

	// +kubebuilder:validation:Minimum=0
	// +optional
	MaxStaleSeconds *int64 `json:"max_stale_seconds,omitempty"`

	// +kubebuilder:validation:Minimum=0
	// +optional
	MinAgeHours *int64 `json:"min_age_hours,omitempty"`

	// +kubebuilder:validation:Enum=off;denylist;allowlist
	// +optional
	CurationMode *string `json:"curation_mode,omitempty"`

	// MemberRepos of a group repository, by repository name. Set it directly
	// or let member_repos_refs / member_repos_selector fill it in.
	// +optional
	MemberRepos []string `json:"member_repos,omitempty"`

	// MemberReposRefs reference Repository resources that become the members.
	// +optional
	MemberReposRefs []xpv2.NamespacedReference `json:"member_repos_refs,omitempty"`

	// MemberReposSelector selects Repository resources that become the members.
	// +optional
	MemberReposSelector *xpv2.NamespacedSelector `json:"member_repos_selector,omitempty"`

	// +optional
	DeployTarget *string `json:"deploy_target,omitempty"`

	// +optional
	PresignDownloads *bool `json:"presign_downloads,omitempty"`

	// +kubebuilder:validation:Minimum=0
	// +optional
	TrashRetentionDays *int64 `json:"trash_retention_days,omitempty"`

	// PurgeOnDelete destroys the repository for good when the resource is
	// deleted. Without it the server only moves the repository to its trash
	// (unless trash_retention_days is 0), where it keeps counting as owned by
	// its project, so a Project that still owns a trashed repository cannot be
	// deleted. The purge needs an administrator token. It is a setting of the
	// provider and is never sent to the server. Default false.
	// +kubebuilder:default=false
	// +optional
	PurgeOnDelete *bool `json:"purge_on_delete,omitempty"`

	// +optional
	ImmutableReleases *bool `json:"immutable_releases,omitempty"`

	// +optional
	MergeProxyVersions *bool `json:"merge_proxy_versions,omitempty"`

	// LoginChallenge makes a group repository answer an anonymous request with
	// 401 instead of 404 when a member is not readable anonymously. Needs
	// OpenArtifact 0.33.0 or later.
	// +optional
	LoginChallenge *bool `json:"login_challenge,omitempty"`

	// AllowFullUnpublish lets versions of any age be unpublished from a hosted
	// npm repository. Needs OpenArtifact 0.33.0 or later.
	// +optional
	AllowFullUnpublish *bool `json:"allow_full_unpublish,omitempty"`

	// +optional
	SignPackages *bool `json:"sign_packages,omitempty"`

	// +optional
	HonourQuayExpiry *bool `json:"honour_quay_expiry,omitempty"`

	// +optional
	RetainCachedFiles *bool `json:"retain_cached_files,omitempty"`

	// +optional
	Quota *RepositoryQuota `json:"quota,omitempty"`

	// +optional
	CurationRules []CurationRule `json:"curation_rules,omitempty"`

	// +optional
	CleanupPolicies []CleanupPolicy `json:"cleanup_policies,omitempty"`
}

// RepositoryObservation are the observable fields of a Repository.
type RepositoryObservation struct {
	// ID of the repository on the server.
	ID string `json:"id,omitempty"`

	// SecretDigests holds, per secret field, a keyed digest of the Secret
	// value last applied to the server. The provider compares it with the
	// current value to detect a rotation; the value itself is never stored.
	SecretDigests map[string]string `json:"secretDigests,omitempty"`
}

// A RepositorySpec defines the desired state of a Repository.
type RepositorySpec struct {
	xpv2.ManagedResourceSpec `json:",inline"`

	ForProvider RepositoryParameters `json:"forProvider"`
}

// A RepositoryStatus represents the observed state of a Repository.
type RepositoryStatus struct {
	xpv2.ManagedResourceStatus `json:",inline"`

	AtProvider RepositoryObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true

// A Repository is a repository of an OpenArtifact server.
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,openartifact},shortName=repo
type Repository struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   RepositorySpec   `json:"spec"`
	Status RepositoryStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// RepositoryList contains a list of Repository.
type RepositoryList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Repository `json:"items"`
}
