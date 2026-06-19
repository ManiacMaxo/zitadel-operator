// Package zitadel wraps the Zitadel Go SDK behind a narrow interface so the
// controllers can be unit-tested against an in-memory fake. All operations are
// organization-scoped: callers pass an orgID and the implementation stamps the
// x-zitadel-orgid header onto the request context.
package zitadel

import (
	"context"
	"errors"
	"time"
)

// ErrNotFound is returned by Get* methods when the resource does not exist in
// Zitadel. Controllers use errors.Is to detect a missing resource and recreate.
var ErrNotFound = errors.New("zitadel: resource not found")

// Client is the set of Zitadel operations the controllers depend on.
type Client interface {
	// Organizations.
	CreateOrganization(ctx context.Context, name string) (orgID string, err error)
	GetOrganization(ctx context.Context, orgID string) (*Organization, error)
	UpdateOrganization(ctx context.Context, orgID, name string) error
	DeleteOrganization(ctx context.Context, orgID string) error

	// Organization domains (org-scoped).
	ListOrgDomains(ctx context.Context, orgID string) ([]OrgDomain, error)
	AddOrgDomain(ctx context.Context, orgID, domain string) error
	GenerateOrgDomainValidation(ctx context.Context, orgID, domain string) (DomainValidation, error)
	ValidateOrgDomain(ctx context.Context, orgID, domain string) error
	SetPrimaryOrgDomain(ctx context.Context, orgID, domain string) error
	RemoveOrgDomain(ctx context.Context, orgID, domain string) error

	// Projects.
	CreateProject(ctx context.Context, orgID string, in ProjectInput) (projectID string, err error)
	GetProject(ctx context.Context, orgID, projectID string) (*Project, error)
	UpdateProject(ctx context.Context, orgID, projectID string, in ProjectInput) error
	DeleteProject(ctx context.Context, orgID, projectID string) error

	// Applications.
	CreateApplication(ctx context.Context, orgID, projectID string, in ApplicationInput) (*ApplicationResult, error)
	GetApplication(ctx context.Context, orgID, projectID, appID string) (*Application, error)
	UpdateApplication(ctx context.Context, orgID, projectID, appID string, in ApplicationInput) error
	DeleteApplication(ctx context.Context, orgID, projectID, appID string) error

	// Machine (service) users.
	CreateMachineUser(ctx context.Context, orgID string, in MachineUserInput) (userID string, err error)
	GetMachineUser(ctx context.Context, orgID, userID string) (*MachineUser, error)
	UpdateMachineUser(ctx context.Context, orgID, userID string, in MachineUserInput) error
	DeleteUser(ctx context.Context, orgID, userID string) error
	AddMachineKey(ctx context.Context, orgID, userID string, expiration *time.Time) (*MachineKey, error)
	AddPersonalAccessToken(ctx context.Context, orgID, userID string, expiration *time.Time) (*PersonalAccessToken, error)
}

// Organization is the observed state of a Zitadel organization.
type Organization struct {
	ID   string
	Name string
}

// OrgDomain is the observed state of a single organization domain.
type OrgDomain struct {
	Name       string
	IsPrimary  bool
	IsVerified bool
}

// DomainValidation carries the challenge a user must publish to prove ownership.
type DomainValidation struct {
	// Type is the validation method, normalized to "DNS" or "HTTP".
	Type string
	// Token is the value to publish (DNS TXT record value or HTTP file content).
	Token string
	// URL is the well-known location for HTTP validation, when applicable.
	URL string
}

// ProjectInput is the desired state of a project.
type ProjectInput struct {
	Name            string
	RoleAssertion   bool
	RoleCheck       bool
	HasProjectCheck bool
}

// Project is the observed state of a project.
type Project struct {
	ID string
	ProjectInput
}

// ApplicationInput is the desired state of an application. Exactly one of OIDC,
// API, or SAML is non-nil, selected by Type.
type ApplicationInput struct {
	Name string
	Type string // "OIDC" | "API" | "SAML"
	OIDC *OIDCAppInput
	API  *APIAppInput
	SAML *SAMLAppInput
}

// OIDCAppInput carries OIDC application settings as raw API enum strings.
type OIDCAppInput struct {
	RedirectURIs           []string
	PostLogoutRedirectURIs []string
	ResponseTypes          []string
	GrantTypes             []string
	AppType                string
	AuthMethodType         string
	DevMode                bool
}

// APIAppInput carries API application settings.
type APIAppInput struct {
	AuthMethodType string
}

// SAMLAppInput carries SAML application settings. Exactly one field is set.
type SAMLAppInput struct {
	MetadataXML []byte
	MetadataURL string
}

// Application is the observed state of an application.
type Application struct {
	ID   string
	Name string
}

// ApplicationResult is returned on application creation. ClientID/ClientSecret
// are only populated for app types that use client credentials, and the secret
// is only ever returned once (at creation).
type ApplicationResult struct {
	AppID        string
	ClientID     string
	ClientSecret string
}

// MachineUserInput is the desired state of a machine user.
type MachineUserInput struct {
	UserName        string
	Name            string
	Description     string
	AccessTokenType string // "Bearer" | "JWT"
}

// MachineUser is the observed state of a machine user.
type MachineUser struct {
	ID string
	MachineUserInput
}

// MachineKey is a generated machine key. KeyData is the downloadable key.json
// and is only returned once, at creation.
type MachineKey struct {
	KeyID   string
	KeyData []byte
}

// PersonalAccessToken is a generated PAT. Token is only returned once.
type PersonalAccessToken struct {
	TokenID string
	Token   string
}
