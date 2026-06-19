package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// OrganizationSpec describes a Zitadel organization (a tenant).
type OrganizationSpec struct {
	CommonSpec `json:",inline"`

	// DisplayName is the organization name shown in Zitadel.
	// +kubebuilder:validation:MinLength=1
	DisplayName string `json:"displayName"`

	// Domains is the set of domain names to attach to the organization. The
	// operator adds any that are missing and verifies them; verification of a
	// custom domain requires you to place the DNS/HTTP challenge surfaced in
	// status.domains.
	// +optional
	Domains []string `json:"domains,omitempty"`

	// PrimaryDomain, when set, must be one of Domains and is set as the
	// organization's primary domain once it is verified.
	// +optional
	PrimaryDomain string `json:"primaryDomain,omitempty"`
}

// DomainStatus reports the observed state of a single org domain.
type DomainStatus struct {
	// Name is the domain.
	Name string `json:"name"`
	// Verified is true once Zitadel has confirmed ownership of the domain.
	Verified bool `json:"verified"`
	// IsPrimary is true if this is the organization's primary domain.
	IsPrimary bool `json:"isPrimary"`
	// ValidationType is the challenge method Zitadel expects ("DNS" or "HTTP"),
	// populated for unverified domains.
	// +optional
	ValidationType string `json:"validationType,omitempty"`
	// ValidationToken is the token to publish for the challenge (as a DNS TXT
	// record or at the well-known HTTP path), populated for unverified domains.
	// +optional
	ValidationToken string `json:"validationToken,omitempty"`
}

// OrganizationStatus reports the reconciled state of the organization.
type OrganizationStatus struct {
	CommonStatus `json:",inline"`

	// OrgID is the Zitadel organization ID.
	// +optional
	OrgID string `json:"orgId,omitempty"`

	// Domains reports per-domain verification state.
	// +listType=map
	// +listMapKey=name
	// +optional
	Domains []DomainStatus `json:"domains,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=org
// +kubebuilder:printcolumn:name="Display Name",type=string,JSONPath=`.spec.displayName`
// +kubebuilder:printcolumn:name="Org ID",type=string,JSONPath=`.status.orgId`
// +kubebuilder:printcolumn:name="Instance",type=string,JSONPath=`.spec.instanceRef`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// Organization is a Zitadel organization (tenant).
type Organization struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   OrganizationSpec   `json:"spec,omitempty"`
	Status OrganizationStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// OrganizationList contains a list of Organization.
type OrganizationList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Organization `json:"items"`
}

func init() {
	SchemeBuilder.Register(&Organization{}, &OrganizationList{})
}
