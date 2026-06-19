package controller

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	iamv1alpha1 "github.com/ManiacMaxo/zitadel-operator/api/v1alpha1"
	"github.com/ManiacMaxo/zitadel-operator/internal/zitadel"
)

// ApplicationReconciler reconciles an Application with a Zitadel application.
type ApplicationReconciler struct {
	base
}

// +kubebuilder:rbac:groups=iam.zitadel.io,resources=applications,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=iam.zitadel.io,resources=applications/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=iam.zitadel.io,resources=applications/finalizers,verbs=update

func (r *ApplicationReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var app iamv1alpha1.Application
	if err := r.Get(ctx, req.NamespacedName, &app); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	zc, cerr := r.clientFor(ctx, app.Spec.InstanceRef)

	stop, res, err := r.handleFinalizerAndDeletion(ctx, &app, app.Spec.DeletionPolicy, func(ctx context.Context) error {
		if cerr != nil || app.Status.AppID == "" {
			return nil
		}
		return zc.DeleteApplication(ctx, app.Status.OrgID, app.Status.ProjectID, app.Status.AppID)
	})
	if stop {
		return res, err
	}

	if cerr != nil {
		return r.fail(ctx, &app, iamv1alpha1.ReasonInstanceNotReady, cerr)
	}

	orgID, projectID, perr := r.resolveProject(ctx, app.Namespace, app.Spec.ProjectRef)
	if perr != nil {
		reason := iamv1alpha1.ReasonError
		if errors.Is(perr, errParentNotReady) {
			reason = iamv1alpha1.ReasonParentNotReady
		}
		return r.fail(ctx, &app, reason, perr)
	}
	app.Status.OrgID = orgID
	app.Status.ProjectID = projectID

	input, err := buildApplicationInput(&app)
	if err != nil {
		return r.fail(ctx, &app, iamv1alpha1.ReasonError, err)
	}

	if app.Status.AppID == "" {
		result, err := zc.CreateApplication(ctx, orgID, projectID, input)
		if err != nil {
			return r.fail(ctx, &app, iamv1alpha1.ReasonError, fmt.Errorf("create application: %w", err))
		}
		app.Status.AppID = result.AppID
		app.Status.ClientID = result.ClientID
		if result.ClientSecret != "" {
			secretName := r.credentialsSecretName(&app)
			data := map[string][]byte{
				"client_id":     []byte(result.ClientID),
				"client_secret": []byte(result.ClientSecret),
			}
			if err := r.upsertCredentialsSecret(ctx, &app, secretName, data); err != nil {
				return r.fail(ctx, &app, iamv1alpha1.ReasonError, fmt.Errorf("write credentials secret: %w", err))
			}
			app.Status.CredentialsSecretName = secretName
		}
		if err := r.Status().Update(ctx, &app); err != nil {
			return ctrl.Result{}, err
		}
	} else {
		_, err := zc.GetApplication(ctx, orgID, projectID, app.Status.AppID)
		switch {
		case errors.Is(err, zitadel.ErrNotFound):
			app.Status.AppID = ""
			_ = r.Status().Update(ctx, &app)
			return ctrl.Result{Requeue: true}, nil
		case err != nil:
			return r.fail(ctx, &app, iamv1alpha1.ReasonError, fmt.Errorf("get application: %w", err))
		default:
			if err := zc.UpdateApplication(ctx, orgID, projectID, app.Status.AppID, input); err != nil {
				return r.fail(ctx, &app, iamv1alpha1.ReasonError, fmt.Errorf("update application: %w", err))
			}
		}
	}

	setReady(&app.Status.Conditions, metav1.ConditionTrue, iamv1alpha1.ReasonSynced, "application synced", app.Generation)
	app.Status.ObservedGeneration = app.Generation
	return r.finishStatus(ctx, &app, 0, nil)
}

func (r *ApplicationReconciler) fail(ctx context.Context, app *iamv1alpha1.Application, reason string, err error) (ctrl.Result, error) {
	setReady(&app.Status.Conditions, metav1.ConditionFalse, reason, err.Error(), app.Generation)
	app.Status.ObservedGeneration = app.Generation
	return r.finishStatus(ctx, app, pendingRequeue, err)
}

func (r *ApplicationReconciler) credentialsSecretName(app *iamv1alpha1.Application) string {
	if app.Spec.CredentialsSecretName != "" {
		return app.Spec.CredentialsSecretName
	}
	return app.Name + "-credentials"
}

func buildApplicationInput(app *iamv1alpha1.Application) (zitadel.ApplicationInput, error) {
	in := zitadel.ApplicationInput{Name: app.Spec.Name, Type: string(app.Spec.Type)}
	switch app.Spec.Type {
	case iamv1alpha1.ApplicationTypeOIDC:
		o := app.Spec.OIDC
		if o == nil {
			o = &iamv1alpha1.OIDCConfig{}
		}
		in.OIDC = &zitadel.OIDCAppInput{
			RedirectURIs:           o.RedirectURIs,
			PostLogoutRedirectURIs: o.PostLogoutRedirectURIs,
			ResponseTypes:          o.ResponseTypes,
			GrantTypes:             o.GrantTypes,
			AppType:                o.AppType,
			AuthMethodType:         o.AuthMethodType,
			DevMode:                o.DevMode,
		}
	case iamv1alpha1.ApplicationTypeAPI:
		a := app.Spec.API
		if a == nil {
			a = &iamv1alpha1.APIConfig{}
		}
		in.API = &zitadel.APIAppInput{AuthMethodType: a.AuthMethodType}
	case iamv1alpha1.ApplicationTypeSAML:
		s := app.Spec.SAML
		if s == nil {
			return in, fmt.Errorf("saml application %q requires spec.saml", app.Name)
		}
		saml := &zitadel.SAMLAppInput{MetadataURL: s.MetadataURL}
		if s.MetadataXML != "" {
			xml, err := base64.StdEncoding.DecodeString(s.MetadataXML)
			if err != nil {
				return in, fmt.Errorf("decode saml metadataXml (must be base64): %w", err)
			}
			saml.MetadataXML = xml
		}
		in.SAML = saml
	default:
		return in, fmt.Errorf("unknown application type %q", app.Spec.Type)
	}
	return in, nil
}

func (r *ApplicationReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&iamv1alpha1.Application{}).
		Owns(&corev1.Secret{}).
		Complete(r)
}
