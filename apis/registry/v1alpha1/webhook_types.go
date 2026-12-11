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
	_ resource.ModernManaged = &Webhook{}
	_ resource.ManagedList   = &WebhookList{}
)

// WebhookParameters are the configurable fields of a Webhook. They carry the
// names of the openartifact.io/v1 Webhook manifest (spec and
// metadata.repository).
type WebhookParameters struct {
	// Repository the webhook belongs to (metadata.repository in a manifest);
	// leave it out for a global webhook. Set it directly or let
	// repository_ref / repository_selector fill it in. It cannot change.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="repository is immutable"
	// +optional
	Repository *string `json:"repository,omitempty"`

	// RepositoryRef references the Repository the webhook belongs to.
	// +optional
	RepositoryRef *xpv2.NamespacedReference `json:"repository_ref,omitempty"`

	// RepositorySelector selects the Repository the webhook belongs to.
	// +optional
	RepositorySelector *xpv2.NamespacedSelector `json:"repository_selector,omitempty"`

	// URL the events are delivered to.
	URL string `json:"url"`

	// SecretSecretRef selects the Secret key that holds the signing secret of
	// the webhook (the manifest's secret secretRef).
	// +optional
	SecretSecretRef *xpv2.LocalSecretKeySelector `json:"secret_secret_ref,omitempty"`

	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=32
	// +kubebuilder:validation:items:Enum=artifact.uploaded;artifact.deleted;repository.created;repository.deleted;artifact.restored;artifact.purged;repository.restored;repository.purged;bundle.promoted;vulnerability.new;scan.completed;vulnerability.found;quarantine.changed;bundle.check_updated
	Events []string `json:"events"`

	// +kubebuilder:validation:Enum=application/json
	// +optional
	ContentType *string `json:"content_type,omitempty"`

	// +kubebuilder:validation:Enum=openartifact;cloudevents;slack;teams;discord
	// +optional
	PayloadFormat *string `json:"payload_format,omitempty"`

	// +optional
	SSLVerify *bool `json:"ssl_verify,omitempty"`

	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=10
	// +optional
	MaxRetries *int64 `json:"max_retries,omitempty"`

	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=30
	// +optional
	TimeoutSeconds *int64 `json:"timeout_seconds,omitempty"`

	// +optional
	Enabled *bool `json:"enabled,omitempty"`
}

// WebhookObservation are the observable fields of a Webhook.
type WebhookObservation struct {
	// ID of the webhook on the server.
	ID string `json:"id,omitempty"`

	// SecretDigests holds, per secret field, a keyed digest of the Secret
	// value last applied to the server. The provider compares it with the
	// current value to detect a rotation; the value itself is never stored.
	SecretDigests map[string]string `json:"secretDigests,omitempty"`
}

// A WebhookSpec defines the desired state of a Webhook.
type WebhookSpec struct {
	xpv2.ManagedResourceSpec `json:",inline"`

	ForProvider WebhookParameters `json:"forProvider"`
}

// A WebhookStatus represents the observed state of a Webhook.
type WebhookStatus struct {
	xpv2.ManagedResourceStatus `json:",inline"`

	AtProvider WebhookObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true

// A Webhook is a webhook of an OpenArtifact server, global or of one repository.
// The external name is the webhook name; with repository set it is unique per repository.
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,openartifact},shortName=wh
type Webhook struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   WebhookSpec   `json:"spec"`
	Status WebhookStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// WebhookList contains a list of Webhook.
type WebhookList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Webhook `json:"items"`
}
