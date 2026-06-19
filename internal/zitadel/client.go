package zitadel

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	zclient "github.com/zitadel/zitadel-go/v3/pkg/client"
	"github.com/zitadel/zitadel-go/v3/pkg/client/middleware"
	applicationV2 "github.com/zitadel/zitadel-go/v3/pkg/client/zitadel/application/v2"
	"github.com/zitadel/zitadel-go/v3/pkg/client/zitadel/management"
	orgV2 "github.com/zitadel/zitadel-go/v3/pkg/client/zitadel/org/v2"
	projectV2 "github.com/zitadel/zitadel-go/v3/pkg/client/zitadel/project/v2"
	userV2 "github.com/zitadel/zitadel-go/v3/pkg/client/zitadel/user/v2"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// realClient implements Client against the Zitadel Go SDK.
type realClient struct {
	api *zclient.Client
}

func newRealClient(api *zclient.Client) *realClient { return &realClient{api: api} }

var _ Client = (*realClient)(nil)

// mapErr converts a gRPC NotFound into the sentinel ErrNotFound.
func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if st, ok := status.FromError(err); ok && st.Code() == codes.NotFound {
		return ErrNotFound
	}
	return err
}

// ignoreNotFound treats a missing resource as success (used on delete).
func ignoreNotFound(err error) error {
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func tsOrNil(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

// ---- Organizations ----

func (c *realClient) CreateOrganization(ctx context.Context, name string) (string, error) {
	resp, err := c.api.OrganizationServiceV2().AddOrganization(ctx, &orgV2.AddOrganizationRequest{Name: name})
	if err != nil {
		return "", err
	}
	return resp.GetOrganizationId(), nil
}

func (c *realClient) GetOrganization(ctx context.Context, orgID string) (*Organization, error) {
	resp, err := c.api.OrganizationServiceV2().ListOrganizations(ctx, &orgV2.ListOrganizationsRequest{
		Queries: []*orgV2.SearchQuery{{
			Query: &orgV2.SearchQuery_IdQuery{IdQuery: &orgV2.OrganizationIDQuery{Id: orgID}},
		}},
	})
	if err != nil {
		return nil, mapErr(err)
	}
	if len(resp.GetResult()) == 0 {
		return nil, ErrNotFound
	}
	o := resp.GetResult()[0]
	return &Organization{ID: o.GetId(), Name: o.GetName()}, nil
}

func (c *realClient) UpdateOrganization(ctx context.Context, orgID, name string) error {
	_, err := c.api.OrganizationServiceV2().UpdateOrganization(ctx, &orgV2.UpdateOrganizationRequest{
		OrganizationId: orgID,
		Name:           name,
	})
	return mapErr(err)
}

func (c *realClient) DeleteOrganization(ctx context.Context, orgID string) error {
	_, err := c.api.OrganizationServiceV2().DeleteOrganization(ctx, &orgV2.DeleteOrganizationRequest{
		OrganizationId: orgID,
	})
	return ignoreNotFound(mapErr(err))
}

// ---- Organization domains ----

func (c *realClient) ListOrgDomains(ctx context.Context, orgID string) ([]OrgDomain, error) {
	resp, err := c.api.OrganizationServiceV2().ListOrganizationDomains(ctx, &orgV2.ListOrganizationDomainsRequest{
		OrganizationId: orgID,
	})
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]OrgDomain, 0, len(resp.GetDomains()))
	for _, d := range resp.GetDomains() {
		out = append(out, OrgDomain{
			Name:       d.GetDomain(),
			IsPrimary:  d.GetIsPrimary(),
			IsVerified: d.GetIsVerified(),
		})
	}
	return out, nil
}

func (c *realClient) AddOrgDomain(ctx context.Context, orgID, domain string) error {
	_, err := c.api.OrganizationServiceV2().AddOrganizationDomain(ctx, &orgV2.AddOrganizationDomainRequest{
		OrganizationId: orgID,
		Domain:         domain,
	})
	return mapErr(err)
}

func (c *realClient) GenerateOrgDomainValidation(ctx context.Context, orgID, domain string) (DomainValidation, error) {
	resp, err := c.api.OrganizationServiceV2().GenerateOrganizationDomainValidation(ctx, &orgV2.GenerateOrganizationDomainValidationRequest{
		OrganizationId: orgID,
		Domain:         domain,
		Type:           orgV2.DomainValidationType_DOMAIN_VALIDATION_TYPE_DNS,
	})
	if err != nil {
		return DomainValidation{}, mapErr(err)
	}
	return DomainValidation{Type: "DNS", Token: resp.GetToken(), URL: resp.GetUrl()}, nil
}

func (c *realClient) ValidateOrgDomain(ctx context.Context, orgID, domain string) error {
	_, err := c.api.OrganizationServiceV2().VerifyOrganizationDomain(ctx, &orgV2.VerifyOrganizationDomainRequest{
		OrganizationId: orgID,
		Domain:         domain,
	})
	return mapErr(err)
}

func (c *realClient) SetPrimaryOrgDomain(ctx context.Context, orgID, domain string) error {
	// Set-primary is only available on Management v1, which derives the org
	// from the x-zitadel-orgid header.
	ctx = middleware.SetOrgID(ctx, orgID)
	_, err := c.api.ManagementService().SetPrimaryOrgDomain(ctx, &management.SetPrimaryOrgDomainRequest{
		Domain: domain,
	})
	return mapErr(err)
}

func (c *realClient) RemoveOrgDomain(ctx context.Context, orgID, domain string) error {
	_, err := c.api.OrganizationServiceV2().DeleteOrganizationDomain(ctx, &orgV2.DeleteOrganizationDomainRequest{
		OrganizationId: orgID,
		Domain:         domain,
	})
	return ignoreNotFound(mapErr(err))
}

// ---- Projects ----

func (c *realClient) CreateProject(ctx context.Context, orgID string, in ProjectInput) (string, error) {
	resp, err := c.api.ProjectServiceV2().CreateProject(ctx, &projectV2.CreateProjectRequest{
		OrganizationId:        orgID,
		Name:                  in.Name,
		ProjectRoleAssertion:  in.RoleAssertion,
		ProjectAccessRequired: in.RoleCheck,
		AuthorizationRequired: in.HasProjectCheck,
	})
	if err != nil {
		return "", err
	}
	return resp.GetProjectId(), nil
}

func (c *realClient) GetProject(ctx context.Context, _, projectID string) (*Project, error) {
	resp, err := c.api.ProjectServiceV2().GetProject(ctx, &projectV2.GetProjectRequest{ProjectId: projectID})
	if err != nil {
		return nil, mapErr(err)
	}
	p := resp.GetProject()
	return &Project{
		ID: projectID,
		ProjectInput: ProjectInput{
			Name:            p.GetName(),
			RoleAssertion:   p.GetProjectRoleAssertion(),
			RoleCheck:       p.GetProjectAccessRequired(),
			HasProjectCheck: p.GetAuthorizationRequired(),
		},
	}, nil
}

func (c *realClient) UpdateProject(ctx context.Context, _, projectID string, in ProjectInput) error {
	name := in.Name
	ra := in.RoleAssertion
	acc := in.RoleCheck
	auth := in.HasProjectCheck
	_, err := c.api.ProjectServiceV2().UpdateProject(ctx, &projectV2.UpdateProjectRequest{
		ProjectId:             projectID,
		Name:                  &name,
		ProjectRoleAssertion:  &ra,
		ProjectAccessRequired: &acc,
		AuthorizationRequired: &auth,
	})
	return mapErr(err)
}

func (c *realClient) DeleteProject(ctx context.Context, _, projectID string) error {
	_, err := c.api.ProjectServiceV2().DeleteProject(ctx, &projectV2.DeleteProjectRequest{ProjectId: projectID})
	return ignoreNotFound(mapErr(err))
}

// ---- Applications ----

func (c *realClient) CreateApplication(ctx context.Context, _, projectID string, in ApplicationInput) (*ApplicationResult, error) {
	req := &applicationV2.CreateApplicationRequest{ProjectId: projectID, Name: in.Name}
	switch strings.ToUpper(in.Type) {
	case "OIDC":
		req.ApplicationType = &applicationV2.CreateApplicationRequest_OidcConfiguration{
			OidcConfiguration: oidcCreateConfig(in.OIDC),
		}
	case "API":
		api := in.API
		if api == nil {
			api = &APIAppInput{}
		}
		req.ApplicationType = &applicationV2.CreateApplicationRequest_ApiConfiguration{
			ApiConfiguration: &applicationV2.CreateAPIApplicationRequest{
				AuthMethodType: apiAuthMethod(api.AuthMethodType),
			},
		}
	case "SAML":
		saml := in.SAML
		if saml == nil {
			return nil, fmt.Errorf("saml application requires saml configuration")
		}
		cfg := &applicationV2.CreateSAMLApplicationRequest{}
		if len(saml.MetadataXML) > 0 {
			cfg.Metadata = &applicationV2.CreateSAMLApplicationRequest_MetadataXml{MetadataXml: saml.MetadataXML}
		} else {
			cfg.Metadata = &applicationV2.CreateSAMLApplicationRequest_MetadataUrl{MetadataUrl: saml.MetadataURL}
		}
		req.ApplicationType = &applicationV2.CreateApplicationRequest_SamlConfiguration{SamlConfiguration: cfg}
	default:
		return nil, fmt.Errorf("unknown application type %q", in.Type)
	}

	resp, err := c.api.ApplicationServiceV2().CreateApplication(ctx, req)
	if err != nil {
		return nil, err
	}
	res := &ApplicationResult{AppID: resp.GetApplicationId()}
	if oc := resp.GetOidcConfiguration(); oc != nil {
		res.ClientID = oc.GetClientId()
		res.ClientSecret = oc.GetClientSecret()
	}
	if ac := resp.GetApiConfiguration(); ac != nil {
		res.ClientID = ac.GetClientId()
		res.ClientSecret = ac.GetClientSecret()
	}
	return res, nil
}

func (c *realClient) GetApplication(ctx context.Context, _, _, appID string) (*Application, error) {
	resp, err := c.api.ApplicationServiceV2().GetApplication(ctx, &applicationV2.GetApplicationRequest{
		ApplicationId: appID,
	})
	if err != nil {
		return nil, mapErr(err)
	}
	a := resp.GetApplication()
	return &Application{ID: appID, Name: a.GetName()}, nil
}

func (c *realClient) UpdateApplication(ctx context.Context, _, projectID, appID string, in ApplicationInput) error {
	req := &applicationV2.UpdateApplicationRequest{
		ApplicationId: appID,
		ProjectId:     projectID,
		Name:          in.Name,
	}
	switch strings.ToUpper(in.Type) {
	case "OIDC":
		if in.OIDC != nil {
			req.ApplicationType = &applicationV2.UpdateApplicationRequest_OidcConfiguration{
				OidcConfiguration: oidcUpdateConfig(in.OIDC),
			}
		}
	case "API":
		if in.API != nil {
			req.ApplicationType = &applicationV2.UpdateApplicationRequest_ApiConfiguration{
				ApiConfiguration: &applicationV2.UpdateAPIApplicationConfigurationRequest{
					AuthMethodType: apiAuthMethod(in.API.AuthMethodType),
				},
			}
		}
	}
	_, err := c.api.ApplicationServiceV2().UpdateApplication(ctx, req)
	return mapErr(err)
}

func (c *realClient) DeleteApplication(ctx context.Context, _, projectID, appID string) error {
	_, err := c.api.ApplicationServiceV2().DeleteApplication(ctx, &applicationV2.DeleteApplicationRequest{
		ApplicationId: appID,
		ProjectId:     projectID,
	})
	return ignoreNotFound(mapErr(err))
}

// ---- Machine (service) users ----

func (c *realClient) CreateMachineUser(ctx context.Context, orgID string, in MachineUserInput) (string, error) {
	username := in.UserName
	description := in.Description
	machine := &userV2.CreateUserRequest_Machine{
		Name:            in.Name,
		AccessTokenType: userAccessTokenType(in.AccessTokenType),
	}
	if description != "" {
		machine.Description = &description
	}
	resp, err := c.api.UserServiceV2().CreateUser(ctx, &userV2.CreateUserRequest{
		OrganizationId: orgID,
		Username:       &username,
		UserType:       &userV2.CreateUserRequest_Machine_{Machine: machine},
	})
	if err != nil {
		return "", err
	}
	return resp.GetId(), nil
}

func (c *realClient) GetMachineUser(ctx context.Context, _, userID string) (*MachineUser, error) {
	resp, err := c.api.UserServiceV2().GetUserByID(ctx, &userV2.GetUserByIDRequest{UserId: userID})
	if err != nil {
		return nil, mapErr(err)
	}
	u := resp.GetUser()
	mu := &MachineUser{ID: userID, MachineUserInput: MachineUserInput{UserName: u.GetUsername()}}
	if m := u.GetMachine(); m != nil {
		mu.Name = m.GetName()
		mu.Description = m.GetDescription()
		mu.AccessTokenType = accessTokenTypeString(m.GetAccessTokenType())
	}
	return mu, nil
}

// UpdateMachineUser is a no-op: machine-user attributes (name, description,
// access token type) are set at creation and are not reconciled in this
// version. Changing them requires recreating the ServiceUser.
func (c *realClient) UpdateMachineUser(_ context.Context, _, _ string, _ MachineUserInput) error {
	return nil
}

func (c *realClient) DeleteUser(ctx context.Context, _, userID string) error {
	_, err := c.api.UserServiceV2().DeleteUser(ctx, &userV2.DeleteUserRequest{UserId: userID})
	return ignoreNotFound(mapErr(err))
}

func (c *realClient) AddMachineKey(ctx context.Context, _, userID string, expiration *time.Time) (*MachineKey, error) {
	resp, err := c.api.UserServiceV2().AddKey(ctx, &userV2.AddKeyRequest{
		UserId:         userID,
		ExpirationDate: tsOrNil(expiration),
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &MachineKey{KeyID: resp.GetKeyId(), KeyData: resp.GetKeyContent()}, nil
}

func (c *realClient) AddPersonalAccessToken(ctx context.Context, _, userID string, expiration *time.Time) (*PersonalAccessToken, error) {
	resp, err := c.api.UserServiceV2().AddPersonalAccessToken(ctx, &userV2.AddPersonalAccessTokenRequest{
		UserId:         userID,
		ExpirationDate: tsOrNil(expiration),
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &PersonalAccessToken{TokenID: resp.GetTokenId(), Token: resp.GetToken()}, nil
}

// ---- enum mapping helpers ----

func oidcCreateConfig(in *OIDCAppInput) *applicationV2.CreateOIDCApplicationRequest {
	if in == nil {
		in = &OIDCAppInput{}
	}
	return &applicationV2.CreateOIDCApplicationRequest{
		RedirectUris:           in.RedirectURIs,
		PostLogoutRedirectUris: in.PostLogoutRedirectURIs,
		ResponseTypes:          oidcResponseTypes(in.ResponseTypes),
		GrantTypes:             oidcGrantTypes(in.GrantTypes),
		ApplicationType:        oidcAppType(in.AppType),
		AuthMethodType:         oidcAuthMethod(in.AuthMethodType),
		DevelopmentMode:        in.DevMode,
	}
}

func oidcUpdateConfig(in *OIDCAppInput) *applicationV2.UpdateOIDCApplicationConfigurationRequest {
	appType := oidcAppType(in.AppType)
	authMethod := oidcAuthMethod(in.AuthMethodType)
	dev := in.DevMode
	return &applicationV2.UpdateOIDCApplicationConfigurationRequest{
		RedirectUris:           in.RedirectURIs,
		PostLogoutRedirectUris: in.PostLogoutRedirectURIs,
		ResponseTypes:          oidcResponseTypes(in.ResponseTypes),
		GrantTypes:             oidcGrantTypes(in.GrantTypes),
		ApplicationType:        &appType,
		AuthMethodType:         &authMethod,
		DevelopmentMode:        &dev,
	}
}

func oidcResponseTypes(in []string) []applicationV2.OIDCResponseType {
	out := make([]applicationV2.OIDCResponseType, 0, len(in))
	for _, s := range in {
		switch strings.ToUpper(s) {
		case "CODE":
			out = append(out, applicationV2.OIDCResponseType_OIDC_RESPONSE_TYPE_CODE)
		case "ID_TOKEN":
			out = append(out, applicationV2.OIDCResponseType_OIDC_RESPONSE_TYPE_ID_TOKEN)
		case "ID_TOKEN_TOKEN":
			out = append(out, applicationV2.OIDCResponseType_OIDC_RESPONSE_TYPE_ID_TOKEN_TOKEN)
		}
	}
	return out
}

func oidcGrantTypes(in []string) []applicationV2.OIDCGrantType {
	out := make([]applicationV2.OIDCGrantType, 0, len(in))
	for _, s := range in {
		switch strings.ToUpper(s) {
		case "AUTHORIZATION_CODE":
			out = append(out, applicationV2.OIDCGrantType_OIDC_GRANT_TYPE_AUTHORIZATION_CODE)
		case "IMPLICIT":
			out = append(out, applicationV2.OIDCGrantType_OIDC_GRANT_TYPE_IMPLICIT)
		case "REFRESH_TOKEN":
			out = append(out, applicationV2.OIDCGrantType_OIDC_GRANT_TYPE_REFRESH_TOKEN)
		case "DEVICE_CODE":
			out = append(out, applicationV2.OIDCGrantType_OIDC_GRANT_TYPE_DEVICE_CODE)
		case "TOKEN_EXCHANGE":
			out = append(out, applicationV2.OIDCGrantType_OIDC_GRANT_TYPE_TOKEN_EXCHANGE)
		}
	}
	return out
}

func oidcAppType(s string) applicationV2.OIDCApplicationType {
	switch strings.ToUpper(s) {
	case "USER_AGENT":
		return applicationV2.OIDCApplicationType_OIDC_APP_TYPE_USER_AGENT
	case "NATIVE":
		return applicationV2.OIDCApplicationType_OIDC_APP_TYPE_NATIVE
	default:
		return applicationV2.OIDCApplicationType_OIDC_APP_TYPE_WEB
	}
}

func oidcAuthMethod(s string) applicationV2.OIDCAuthMethodType {
	switch strings.ToUpper(s) {
	case "POST":
		return applicationV2.OIDCAuthMethodType_OIDC_AUTH_METHOD_TYPE_POST
	case "NONE":
		return applicationV2.OIDCAuthMethodType_OIDC_AUTH_METHOD_TYPE_NONE
	case "PRIVATE_KEY_JWT":
		return applicationV2.OIDCAuthMethodType_OIDC_AUTH_METHOD_TYPE_PRIVATE_KEY_JWT
	default:
		return applicationV2.OIDCAuthMethodType_OIDC_AUTH_METHOD_TYPE_BASIC
	}
}

func apiAuthMethod(s string) applicationV2.APIAuthMethodType {
	if strings.ToUpper(s) == "PRIVATE_KEY_JWT" {
		return applicationV2.APIAuthMethodType_API_AUTH_METHOD_TYPE_PRIVATE_KEY_JWT
	}
	return applicationV2.APIAuthMethodType_API_AUTH_METHOD_TYPE_BASIC
}

func userAccessTokenType(s string) userV2.AccessTokenType {
	if strings.EqualFold(s, "JWT") {
		return userV2.AccessTokenType_ACCESS_TOKEN_TYPE_JWT
	}
	return userV2.AccessTokenType_ACCESS_TOKEN_TYPE_BEARER
}

func accessTokenTypeString(t userV2.AccessTokenType) string {
	if t == userV2.AccessTokenType_ACCESS_TOKEN_TYPE_JWT {
		return "JWT"
	}
	return "Bearer"
}
