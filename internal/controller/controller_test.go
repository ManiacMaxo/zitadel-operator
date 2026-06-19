package controller

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	iamv1alpha1 "github.com/ManiacMaxo/zitadel-operator/api/v1alpha1"
	"github.com/ManiacMaxo/zitadel-operator/internal/zitadel"
)

func testScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(s); err != nil {
		t.Fatalf("add client-go scheme: %v", err)
	}
	if err := iamv1alpha1.AddToScheme(s); err != nil {
		t.Fatalf("add iam scheme: %v", err)
	}
	return s
}

func newTestBase(t *testing.T, fake *zitadel.Fake, objs ...client.Object) (base, client.Client) {
	t.Helper()
	s := testScheme(t)
	cl := fakeclient.NewClientBuilder().
		WithScheme(s).
		WithStatusSubresource(
			&iamv1alpha1.ZitadelInstance{},
			&iamv1alpha1.Organization{},
			&iamv1alpha1.Project{},
			&iamv1alpha1.Application{},
			&iamv1alpha1.ServiceUser{},
		).
		WithObjects(objs...).
		Build()
	factory := zitadel.NewFactoryWithBuilder(func(context.Context, zitadel.InstanceConfig) (zitadel.Client, error) {
		return fake, nil
	})
	return base{Client: cl, Scheme: s, Zitadel: factory}, cl
}

func instanceAndKey() (*iamv1alpha1.ZitadelInstance, *corev1.Secret) {
	inst := &iamv1alpha1.ZitadelInstance{
		ObjectMeta: metav1.ObjectMeta{Name: "prod"},
		Spec: iamv1alpha1.ZitadelInstanceSpec{
			Host:         "zitadel.example.com",
			KeySecretRef: iamv1alpha1.SecretKeyReference{Name: "key", Namespace: "zitadel-system", Key: "key.json"},
		},
	}
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "key", Namespace: "zitadel-system"},
		Data:       map[string][]byte{"key.json": []byte("{}")},
	}
	return inst, secret
}

func reqFor(o client.Object) ctrl.Request {
	return ctrl.Request{NamespacedName: types.NamespacedName{Name: o.GetName(), Namespace: o.GetNamespace()}}
}

func TestOrganizationReconcile_CreatesOrgAndVerifiesDomain(t *testing.T) {
	ctx := context.Background()
	inst, key := instanceAndKey()
	org := &iamv1alpha1.Organization{
		ObjectMeta: metav1.ObjectMeta{Name: "acme", Namespace: "default"},
		Spec: iamv1alpha1.OrganizationSpec{
			CommonSpec:    iamv1alpha1.CommonSpec{InstanceRef: "prod"},
			DisplayName:   "Acme Corp",
			Domains:       []string{"acme.example.com"},
			PrimaryDomain: "acme.example.com",
		},
	}
	fake := zitadel.NewFake()
	fake.AutoVerifyDomains = true
	b, cl := newTestBase(t, fake, inst, key, org)
	r := &OrganizationReconciler{base: b}

	if _, err := r.Reconcile(ctx, reqFor(org)); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	var got iamv1alpha1.Organization
	if err := cl.Get(ctx, reqFor(org).NamespacedName, &got); err != nil {
		t.Fatalf("get org: %v", err)
	}
	if got.Status.OrgID == "" {
		t.Fatalf("expected status.OrgID to be set")
	}
	if len(fake.Orgs) != 1 {
		t.Fatalf("expected 1 org in zitadel, got %d", len(fake.Orgs))
	}
	if len(got.Status.Domains) != 1 || !got.Status.Domains[0].Verified {
		t.Fatalf("expected verified domain in status, got %+v", got.Status.Domains)
	}
	if !got.Status.Domains[0].IsPrimary {
		t.Fatalf("expected domain to be primary")
	}
}

func TestOrganizationReconcile_UnverifiedDomainSurfacesToken(t *testing.T) {
	ctx := context.Background()
	inst, key := instanceAndKey()
	org := &iamv1alpha1.Organization{
		ObjectMeta: metav1.ObjectMeta{Name: "acme", Namespace: "default"},
		Spec: iamv1alpha1.OrganizationSpec{
			CommonSpec:  iamv1alpha1.CommonSpec{InstanceRef: "prod"},
			DisplayName: "Acme Corp",
			Domains:     []string{"acme.example.com"},
		},
	}
	fake := zitadel.NewFake() // AutoVerifyDomains false -> stays unverified
	b, cl := newTestBase(t, fake, inst, key, org)
	r := &OrganizationReconciler{base: b}

	if _, err := r.Reconcile(ctx, reqFor(org)); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	var got iamv1alpha1.Organization
	_ = cl.Get(ctx, reqFor(org).NamespacedName, &got)
	if len(got.Status.Domains) != 1 {
		t.Fatalf("expected one domain status, got %+v", got.Status.Domains)
	}
	d := got.Status.Domains[0]
	if d.Verified {
		t.Fatalf("domain should be unverified")
	}
	if d.ValidationToken == "" || d.ValidationType == "" {
		t.Fatalf("expected validation token/type to be surfaced, got %+v", d)
	}
	if cond := readyOf(got.Status.Conditions); cond != metav1.ConditionFalse {
		t.Fatalf("expected Ready=False while domain pending, got %v", cond)
	}
}

func TestProjectReconcile_RequeuesUntilOrgReady(t *testing.T) {
	ctx := context.Background()
	inst, key := instanceAndKey()
	// Organization exists but has no OrgID yet.
	org := &iamv1alpha1.Organization{
		ObjectMeta: metav1.ObjectMeta{Name: "acme", Namespace: "default"},
		Spec:       iamv1alpha1.OrganizationSpec{CommonSpec: iamv1alpha1.CommonSpec{InstanceRef: "prod"}, DisplayName: "Acme"},
	}
	proj := &iamv1alpha1.Project{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Spec: iamv1alpha1.ProjectSpec{
			CommonSpec:      iamv1alpha1.CommonSpec{InstanceRef: "prod"},
			OrganizationRef: "acme",
			Name:            "Web",
		},
	}
	fake := zitadel.NewFake()
	b, cl := newTestBase(t, fake, inst, key, org, proj)
	r := &ProjectReconciler{base: b}

	res, err := r.Reconcile(ctx, reqFor(proj))
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if res.RequeueAfter == 0 {
		t.Fatalf("expected requeue while parent not ready")
	}
	if len(fake.Projects) != 0 {
		t.Fatalf("project should not be created before org is ready")
	}

	// Now mark the org ready and reconcile again.
	org.Status.OrgID = "org-1"
	if err := cl.Status().Update(ctx, org); err != nil {
		t.Fatalf("update org status: %v", err)
	}
	if _, err := r.Reconcile(ctx, reqFor(proj)); err != nil {
		t.Fatalf("reconcile 2: %v", err)
	}
	var got iamv1alpha1.Project
	_ = cl.Get(ctx, reqFor(proj).NamespacedName, &got)
	if got.Status.ProjectID == "" || got.Status.OrgID != "org-1" {
		t.Fatalf("expected project created with resolved org, got %+v", got.Status)
	}
	if len(fake.Projects) != 1 {
		t.Fatalf("expected 1 project in zitadel, got %d", len(fake.Projects))
	}
}

func TestApplicationReconcile_OIDCWritesCredentialsSecret(t *testing.T) {
	ctx := context.Background()
	inst, key := instanceAndKey()
	proj := &iamv1alpha1.Project{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Spec:       iamv1alpha1.ProjectSpec{CommonSpec: iamv1alpha1.CommonSpec{InstanceRef: "prod"}, OrganizationRef: "acme", Name: "Web"},
		Status:     iamv1alpha1.ProjectStatus{ProjectID: "project-1", OrgID: "org-1"},
	}
	app := &iamv1alpha1.Application{
		ObjectMeta: metav1.ObjectMeta{Name: "frontend", Namespace: "default"},
		Spec: iamv1alpha1.ApplicationSpec{
			CommonSpec: iamv1alpha1.CommonSpec{InstanceRef: "prod"},
			ProjectRef: "web",
			Name:       "Frontend",
			Type:       iamv1alpha1.ApplicationTypeOIDC,
			OIDC:       &iamv1alpha1.OIDCConfig{RedirectURIs: []string{"https://x/cb"}, ResponseTypes: []string{"CODE"}, GrantTypes: []string{"AUTHORIZATION_CODE"}},
		},
	}
	fake := zitadel.NewFake()
	b, cl := newTestBase(t, fake, inst, key, proj, app)
	// Project status is part of the object but fake client needs it set via status update.
	if err := cl.Status().Update(ctx, proj); err != nil {
		t.Fatalf("seed project status: %v", err)
	}
	r := &ApplicationReconciler{base: b}

	if _, err := r.Reconcile(ctx, reqFor(app)); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	var got iamv1alpha1.Application
	_ = cl.Get(ctx, reqFor(app).NamespacedName, &got)
	if got.Status.AppID == "" || got.Status.ClientID == "" {
		t.Fatalf("expected app + client id set, got %+v", got.Status)
	}
	wantSecret := "frontend-credentials"
	if got.Status.CredentialsSecretName != wantSecret {
		t.Fatalf("expected credentials secret %q, got %q", wantSecret, got.Status.CredentialsSecretName)
	}
	var secret corev1.Secret
	if err := cl.Get(ctx, types.NamespacedName{Name: wantSecret, Namespace: "default"}, &secret); err != nil {
		t.Fatalf("get credentials secret: %v", err)
	}
	if len(secret.Data["client_secret"]) == 0 || len(secret.Data["client_id"]) == 0 {
		t.Fatalf("expected client_id/client_secret in secret, got %v", secret.Data)
	}
	if len(secret.OwnerReferences) == 0 {
		t.Fatalf("expected credentials secret to be owned by the Application")
	}
}

func TestServiceUserReconcile_GeneratesKeySecret(t *testing.T) {
	ctx := context.Background()
	inst, key := instanceAndKey()
	org := &iamv1alpha1.Organization{
		ObjectMeta: metav1.ObjectMeta{Name: "acme", Namespace: "default"},
		Spec:       iamv1alpha1.OrganizationSpec{CommonSpec: iamv1alpha1.CommonSpec{InstanceRef: "prod"}, DisplayName: "Acme"},
		Status:     iamv1alpha1.OrganizationStatus{OrgID: "org-1"},
	}
	su := &iamv1alpha1.ServiceUser{
		ObjectMeta: metav1.ObjectMeta{Name: "ci", Namespace: "default"},
		Spec: iamv1alpha1.ServiceUserSpec{
			CommonSpec:      iamv1alpha1.CommonSpec{InstanceRef: "prod"},
			OrganizationRef: "acme",
			UserName:        "ci",
			Name:            "CI",
			Key:             &iamv1alpha1.MachineKeySpec{Enabled: true},
		},
	}
	fake := zitadel.NewFake()
	b, cl := newTestBase(t, fake, inst, key, org, su)
	if err := cl.Status().Update(ctx, org); err != nil {
		t.Fatalf("seed org status: %v", err)
	}
	r := &ServiceUserReconciler{base: b}

	if _, err := r.Reconcile(ctx, reqFor(su)); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	var got iamv1alpha1.ServiceUser
	_ = cl.Get(ctx, reqFor(su).NamespacedName, &got)
	if got.Status.UserID == "" || got.Status.KeyID == "" {
		t.Fatalf("expected user + key ids set, got %+v", got.Status)
	}
	var secret corev1.Secret
	if err := cl.Get(ctx, types.NamespacedName{Name: "ci-credentials", Namespace: "default"}, &secret); err != nil {
		t.Fatalf("get key secret: %v", err)
	}
	if len(secret.Data["key.json"]) == 0 {
		t.Fatalf("expected key.json in secret")
	}
}

func TestDeletionPolicyDelete_RemovesRemoteOrg(t *testing.T) {
	ctx := context.Background()
	inst, key := instanceAndKey()
	org := &iamv1alpha1.Organization{
		ObjectMeta: metav1.ObjectMeta{Name: "acme", Namespace: "default"},
		Spec: iamv1alpha1.OrganizationSpec{
			CommonSpec:  iamv1alpha1.CommonSpec{InstanceRef: "prod", DeletionPolicy: iamv1alpha1.DeletionPolicyDelete},
			DisplayName: "Acme",
		},
	}
	fake := zitadel.NewFake()
	b, cl := newTestBase(t, fake, inst, key, org)
	r := &OrganizationReconciler{base: b}

	// First reconcile: should create the org and add the finalizer.
	if _, err := r.Reconcile(ctx, reqFor(org)); err != nil {
		t.Fatalf("reconcile create: %v", err)
	}
	// Reconcile again so creation completes after the finalizer was added.
	if _, err := r.Reconcile(ctx, reqFor(org)); err != nil {
		t.Fatalf("reconcile create 2: %v", err)
	}
	var created iamv1alpha1.Organization
	_ = cl.Get(ctx, reqFor(org).NamespacedName, &created)
	if !controllerutil.ContainsFinalizer(&created, iamv1alpha1.Finalizer) {
		t.Fatalf("expected finalizer to be set under Delete policy")
	}
	if len(fake.Orgs) != 1 {
		t.Fatalf("expected org created, got %d", len(fake.Orgs))
	}

	// Delete the CR; the fake client honors finalizers and sets DeletionTimestamp.
	if err := cl.Delete(ctx, &created); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := r.Reconcile(ctx, reqFor(org)); err != nil {
		t.Fatalf("reconcile delete: %v", err)
	}
	if len(fake.Orgs) != 0 {
		t.Fatalf("expected remote org removed under Delete policy, got %d", len(fake.Orgs))
	}
}

func readyOf(conds []metav1.Condition) metav1.ConditionStatus {
	for _, c := range conds {
		if c.Type == iamv1alpha1.ConditionReady {
			return c.Status
		}
	}
	return metav1.ConditionUnknown
}
