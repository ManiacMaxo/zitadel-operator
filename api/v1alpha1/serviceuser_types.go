package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// AccessTokenType selects the token format issued for the service user.
// +kubebuilder:validation:Enum=Bearer;JWT
type AccessTokenType string

const (
	AccessTokenTypeBearer AccessTokenType = "Bearer"
	AccessTokenTypeJWT    AccessTokenType = "JWT"
)

// MachineKeySpec requests a machine key (a downloadable JSON private key used
// for JWT-profile authentication).
type MachineKeySpec struct {
	// Enabled requests generation of a machine key written to the credentials
	// Secret under "key.json".
	Enabled bool `json:"enabled"`
	// ExpirationDate optionally bounds the key's validity (RFC3339). If unset,
	// the key does not expire.
	// +optional
	ExpirationDate *metav1.Time `json:"expirationDate,omitempty"`
}

// PersonalAccessTokenSpec requests a PAT (an opaque bearer token).
type PersonalAccessTokenSpec struct {
	// Enabled requests generation of a PAT written to the credentials Secret
	// under "token".
	Enabled bool `json:"enabled"`
	// ExpirationDate optionally bounds the token's validity (RFC3339).
	// +optional
	ExpirationDate *metav1.Time `json:"expirationDate,omitempty"`
}

// ServiceUserSpec describes a Zitadel machine (service) user.
type ServiceUserSpec struct {
	CommonSpec `json:",inline"`

	// OrganizationRef is the metadata.name of the Organization (in the same
	// namespace) the user belongs to.
	// +kubebuilder:validation:MinLength=1
	OrganizationRef string `json:"organizationRef"`

	// UserName is the unique login name of the machine user.
	// +kubebuilder:validation:MinLength=1
	UserName string `json:"userName"`

	// Name is the display name.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`

	// +optional
	Description string `json:"description,omitempty"`

	// AccessTokenType is the issued token format. Defaults to Bearer.
	// +kubebuilder:default=Bearer
	// +optional
	AccessTokenType AccessTokenType `json:"accessTokenType,omitempty"`

	// Key requests a machine key (key.json) be generated for this user.
	// +optional
	Key *MachineKeySpec `json:"key,omitempty"`

	// PAT requests a personal access token be generated for this user.
	// +optional
	PAT *PersonalAccessTokenSpec `json:"pat,omitempty"`

	// CredentialsSecretName is the Secret the operator creates to hold the
	// generated key/token. Defaults to "<name>-credentials".
	// +optional
	CredentialsSecretName string `json:"credentialsSecretName,omitempty"`
}

// ServiceUserStatus reports the reconciled state of the service user.
type ServiceUserStatus struct {
	CommonStatus `json:",inline"`

	// UserID is the Zitadel user ID.
	// +optional
	UserID string `json:"userId,omitempty"`
	// OrgID is the resolved Zitadel organization ID.
	// +optional
	OrgID string `json:"orgId,omitempty"`
	// KeyID is the ID of the generated machine key, if any.
	// +optional
	KeyID string `json:"keyId,omitempty"`
	// TokenID is the ID of the generated PAT, if any.
	// +optional
	TokenID string `json:"tokenId,omitempty"`
	// CredentialsSecretName is the Secret holding the generated credentials.
	// +optional
	CredentialsSecretName string `json:"credentialsSecretName,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=su
// +kubebuilder:printcolumn:name="User Name",type=string,JSONPath=`.spec.userName`
// +kubebuilder:printcolumn:name="User ID",type=string,JSONPath=`.status.userId`
// +kubebuilder:printcolumn:name="Org",type=string,JSONPath=`.spec.organizationRef`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// ServiceUser is a Zitadel machine user, optionally with a generated key/PAT.
type ServiceUser struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ServiceUserSpec   `json:"spec,omitempty"`
	Status ServiceUserStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ServiceUserList contains a list of ServiceUser.
type ServiceUserList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ServiceUser `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ServiceUser{}, &ServiceUserList{})
}
