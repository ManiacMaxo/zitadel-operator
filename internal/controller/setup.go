package controller

import (
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/ManiacMaxo/zitadel-operator/internal/zitadel"
)

// SetupAll registers every reconciler with the manager, sharing one Zitadel
// client factory.
func SetupAll(mgr ctrl.Manager, factory *zitadel.Factory) error {
	b := base{Client: mgr.GetClient(), Scheme: mgr.GetScheme(), Zitadel: factory}

	if err := (&ZitadelInstanceReconciler{base: b}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&OrganizationReconciler{base: b}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&ProjectReconciler{base: b}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&ApplicationReconciler{base: b}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&ServiceUserReconciler{base: b}).SetupWithManager(mgr); err != nil {
		return err
	}
	return nil
}
