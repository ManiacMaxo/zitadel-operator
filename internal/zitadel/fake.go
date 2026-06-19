package zitadel

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Fake is an in-memory implementation of Client for tests. It is safe for
// concurrent use. IDs are assigned from a monotonic counter.
type Fake struct {
	mu      sync.Mutex
	counter int

	Orgs     map[string]*Organization         // orgID -> org
	Domains  map[string]map[string]*OrgDomain // orgID -> domain name -> domain
	Projects map[string]*Project              // projectID -> project
	Apps     map[string]*Application          // appID -> app
	Users    map[string]*MachineUser          // userID -> user

	// AutoVerifyDomains, when true, marks domains verified as soon as they are
	// added (useful for exercising the primary-domain path without a challenge).
	AutoVerifyDomains bool
}

// NewFake returns an initialized Fake.
func NewFake() *Fake {
	return &Fake{
		Orgs:     map[string]*Organization{},
		Domains:  map[string]map[string]*OrgDomain{},
		Projects: map[string]*Project{},
		Apps:     map[string]*Application{},
		Users:    map[string]*MachineUser{},
	}
}

var _ Client = (*Fake)(nil)

func (f *Fake) nextID(prefix string) string {
	f.counter++
	return fmt.Sprintf("%s-%d", prefix, f.counter)
}

func (f *Fake) CreateOrganization(_ context.Context, name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := f.nextID("org")
	f.Orgs[id] = &Organization{ID: id, Name: name}
	f.Domains[id] = map[string]*OrgDomain{}
	return id, nil
}

func (f *Fake) GetOrganization(_ context.Context, orgID string) (*Organization, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.Orgs[orgID]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *o
	return &cp, nil
}

func (f *Fake) UpdateOrganization(_ context.Context, orgID, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.Orgs[orgID]
	if !ok {
		return ErrNotFound
	}
	o.Name = name
	return nil
}

func (f *Fake) DeleteOrganization(_ context.Context, orgID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.Orgs[orgID]; !ok {
		return ErrNotFound
	}
	delete(f.Orgs, orgID)
	delete(f.Domains, orgID)
	return nil
}

func (f *Fake) ListOrgDomains(_ context.Context, orgID string) ([]OrgDomain, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	doms, ok := f.Domains[orgID]
	if !ok {
		return nil, ErrNotFound
	}
	out := make([]OrgDomain, 0, len(doms))
	for _, d := range doms {
		out = append(out, *d)
	}
	return out, nil
}

func (f *Fake) AddOrgDomain(_ context.Context, orgID, domain string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	doms, ok := f.Domains[orgID]
	if !ok {
		return ErrNotFound
	}
	doms[domain] = &OrgDomain{Name: domain, IsVerified: f.AutoVerifyDomains}
	return nil
}

func (f *Fake) GenerateOrgDomainValidation(_ context.Context, orgID, domain string) (DomainValidation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	doms, ok := f.Domains[orgID]
	if !ok {
		return DomainValidation{}, ErrNotFound
	}
	if _, ok := doms[domain]; !ok {
		return DomainValidation{}, ErrNotFound
	}
	return DomainValidation{Type: "DNS", Token: "token-" + domain}, nil
}

func (f *Fake) ValidateOrgDomain(_ context.Context, orgID, domain string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	doms, ok := f.Domains[orgID]
	if !ok {
		return ErrNotFound
	}
	d, ok := doms[domain]
	if !ok {
		return ErrNotFound
	}
	d.IsVerified = true
	return nil
}

func (f *Fake) SetPrimaryOrgDomain(_ context.Context, orgID, domain string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	doms, ok := f.Domains[orgID]
	if !ok {
		return ErrNotFound
	}
	if _, ok := doms[domain]; !ok {
		return ErrNotFound
	}
	for name, d := range doms {
		d.IsPrimary = name == domain
	}
	return nil
}

func (f *Fake) RemoveOrgDomain(_ context.Context, orgID, domain string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	doms, ok := f.Domains[orgID]
	if !ok {
		return ErrNotFound
	}
	if _, ok := doms[domain]; !ok {
		return ErrNotFound
	}
	delete(doms, domain)
	return nil
}

func (f *Fake) CreateProject(_ context.Context, _ string, in ProjectInput) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := f.nextID("project")
	f.Projects[id] = &Project{ID: id, ProjectInput: in}
	return id, nil
}

func (f *Fake) GetProject(_ context.Context, _, projectID string) (*Project, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.Projects[projectID]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *p
	return &cp, nil
}

func (f *Fake) UpdateProject(_ context.Context, _, projectID string, in ProjectInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.Projects[projectID]
	if !ok {
		return ErrNotFound
	}
	p.ProjectInput = in
	return nil
}

func (f *Fake) DeleteProject(_ context.Context, _, projectID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.Projects[projectID]; !ok {
		return ErrNotFound
	}
	delete(f.Projects, projectID)
	return nil
}

func (f *Fake) CreateApplication(_ context.Context, _, _ string, in ApplicationInput) (*ApplicationResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := f.nextID("app")
	f.Apps[id] = &Application{ID: id, Name: in.Name}
	res := &ApplicationResult{AppID: id}
	switch in.Type {
	case "OIDC", "API":
		res.ClientID = f.nextID("client")
		res.ClientSecret = f.nextID("secret")
	}
	return res, nil
}

func (f *Fake) GetApplication(_ context.Context, _, _, appID string) (*Application, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a, ok := f.Apps[appID]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *a
	return &cp, nil
}

func (f *Fake) UpdateApplication(_ context.Context, _, _, appID string, in ApplicationInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	a, ok := f.Apps[appID]
	if !ok {
		return ErrNotFound
	}
	a.Name = in.Name
	return nil
}

func (f *Fake) DeleteApplication(_ context.Context, _, _, appID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.Apps[appID]; !ok {
		return ErrNotFound
	}
	delete(f.Apps, appID)
	return nil
}

func (f *Fake) CreateMachineUser(_ context.Context, _ string, in MachineUserInput) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := f.nextID("user")
	f.Users[id] = &MachineUser{ID: id, MachineUserInput: in}
	return id, nil
}

func (f *Fake) GetMachineUser(_ context.Context, _, userID string) (*MachineUser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.Users[userID]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *u
	return &cp, nil
}

func (f *Fake) UpdateMachineUser(_ context.Context, _, userID string, in MachineUserInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.Users[userID]
	if !ok {
		return ErrNotFound
	}
	u.MachineUserInput = in
	return nil
}

func (f *Fake) DeleteUser(_ context.Context, _, userID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.Users[userID]; !ok {
		return ErrNotFound
	}
	delete(f.Users, userID)
	return nil
}

func (f *Fake) AddMachineKey(_ context.Context, _, userID string, _ *time.Time) (*MachineKey, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.Users[userID]; !ok {
		return nil, ErrNotFound
	}
	id := f.nextID("key")
	return &MachineKey{KeyID: id, KeyData: []byte(fmt.Sprintf(`{"keyId":%q}`, id))}, nil
}

func (f *Fake) AddPersonalAccessToken(_ context.Context, _, userID string, _ *time.Time) (*PersonalAccessToken, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.Users[userID]; !ok {
		return nil, ErrNotFound
	}
	id := f.nextID("pat")
	return &PersonalAccessToken{TokenID: id, Token: "token-" + id}, nil
}
