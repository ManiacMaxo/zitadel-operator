package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ProjectSpec describes a Zitadel project.
type ProjectSpec struct {
	CommonSpec `json:",inline"`

	// OrganizationRef is the metadata.name of the Organization (in the same
	// namespace) that owns this project.
	// +kubebuilder:validation:MinLength=1
	OrganizationRef string `json:"organizationRef"`

	// Name is the project name.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`

	// RoleAssertion includes granted roles in the access/ID token.
	// +optional
	RoleAssertion bool `json:"roleAssertion,omitempty"`

	// RoleCheck enforces that a user must have a granted role to authenticate.
	// +optional
	RoleCheck bool `json:"roleCheck,omitempty"`

	// HasProjectCheck enforces that a user's organization must be granted the
	// project to authenticate.
	// +optional
	HasProjectCheck bool `json:"hasProjectCheck,omitempty"`
}

// ProjectStatus reports the reconciled state of the project.
type ProjectStatus struct {
	CommonStatus `json:",inline"`

	// ProjectID is the Zitadel project ID.
	// +optional
	ProjectID string `json:"projectId,omitempty"`

	// OrgID is the resolved Zitadel organization ID that owns the project.
	// +optional
	OrgID string `json:"orgId,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Name",type=string,JSONPath=`.spec.name`
// +kubebuilder:printcolumn:name="Project ID",type=string,JSONPath=`.status.projectId`
// +kubebuilder:printcolumn:name="Org",type=string,JSONPath=`.spec.organizationRef`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// Project is a Zitadel project: a container for applications and roles.
type Project struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ProjectSpec   `json:"spec,omitempty"`
	Status ProjectStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ProjectList contains a list of Project.
type ProjectList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Project `json:"items"`
}

func init() {
	SchemeBuilder.Register(&Project{}, &ProjectList{})
}
