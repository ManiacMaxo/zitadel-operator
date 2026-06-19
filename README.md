# zitadel-operator

A Kubernetes operator that manages [Zitadel](https://zitadel.com) IAM resources
declaratively through Custom Resources. Apply YAML, and the operator converges
the live Zitadel state to match — built with
[controller-runtime](https://github.com/kubernetes-sigs/controller-runtime) and
the official [Zitadel Go SDK v3](https://github.com/zitadel/zitadel-go).

## Custom Resources

All kinds live under the `iam.zitadel.io/v1alpha1` API group.

| Kind | Scope | Maps to | Notes |
|------|-------|---------|-------|
| `ZitadelInstance` | Cluster | A Zitadel instance connection | `metadata.name` is the short constant referenced by `instanceRef`. |
| `Organization` | Namespaced | Zitadel organization (tenant) | Manages verified domains + primary domain. |
| `Project` | Namespaced | Zitadel project | References an `Organization`. |
| `Application` | Namespaced | Zitadel app (OIDC/API/SAML) | References a `Project`; writes client credentials to a Secret. |
| `ServiceUser` | Namespaced | Zitadel machine user | Optionally generates a key (`key.json`) / PAT into a Secret. |

### How references work

Every resource sets `spec.instanceRef` (the `ZitadelInstance` name). Children
reference parents by CR name (`organizationRef`, `projectRef`); the operator
resolves the underlying Zitadel IDs (`orgId`, `projectId`, `appId`, `userId`)
and records them in `.status`. The spec stays declarative.

### One or many instances

The operator supports a single Zitadel instance or many — uniformly. Create one
`ZitadelInstance` per instance, each pointing at a Secret that holds the
service-account key JSON for a machine user with the instance-level superuser
role (**IAM_OWNER**). Resources select an instance by name.

### Deletion policy

Deletion is **orphan-by-default**: deleting a CR leaves the Zitadel resource
intact. Set `spec.deletionPolicy: Delete` on a resource to instead remove the
underlying Zitadel resource (a finalizer performs the remote delete).

## Architecture

```
api/v1alpha1/        CRD types (+ generated deepcopy / CRD manifests)
cmd/main.go          manager entrypoint
internal/controller/ one reconciler per CRD + shared helpers
internal/zitadel/    SDK wrapper behind a narrow interface, an instanceRef->client
                     cache, and an in-memory fake for tests
config/              CRDs, RBAC, manager Deployment, and samples
```

The controllers depend on the `zitadel.Client` interface, never the SDK
directly, so they are unit-tested against `zitadel.Fake` (with a controller-runtime
fake API client) without a live Zitadel or envtest binaries.
The `zitadel.Factory` caches one SDK client per instance, keyed by the instance
generation and the key Secret's resourceVersion, so a rotated key or changed
host rebuilds the client automatically.

## Getting started

### Prerequisites

- A Kubernetes cluster and `kubectl`
- A reachable Zitadel instance and an IAM_OWNER machine-user key (`key.json`)

### Deploy to the cluster

The operator ships as a Helm chart published to GHCR — install it with one
command (no clone, no build):

```sh
helm install zitadel-operator \
  oci://ghcr.io/maniacmaxo/charts/zitadel-operator \
  --namespace zitadel-operator-system --create-namespace
```

Pin a release with `--version <x.y.z>`, and see
`charts/zitadel-operator/values.yaml` for configurable values (image tag,
replicas, resources, leader election, …).

> **Upgrading CRDs:** Helm does not upgrade CRDs that already exist in the
> cluster. When a new release changes the CRDs, re-apply them manually
> (`helm pull … --untar` then `kubectl apply -f zitadel-operator/crds/`).

<details>
<summary>Deploy from a source checkout instead</summary>

```sh
make deploy   # applies config/crd, config/rbac, and config/manager
```

`make deploy` uses the published `ghcr.io/maniacmaxo/zitadel-operator:latest`
image; set a specific tag in `config/manager/manager.yaml` to pin a version.

</details>

### Configure an instance and create resources

```sh
# 1. Store the IAM_OWNER service-account key (do not commit real keys):
kubectl create namespace zitadel-system
kubectl -n zitadel-system create secret generic zitadel-prod-key \
    --from-file=key.json=/path/to/key.json

# 2. Register the instance and create resources:
kubectl apply -f config/samples/iam_v1alpha1_zitadelinstance.yaml
kubectl apply -f config/samples/iam_v1alpha1_organization.yaml
kubectl apply -f config/samples/iam_v1alpha1_project.yaml
kubectl apply -f config/samples/iam_v1alpha1_application.yaml
kubectl apply -f config/samples/iam_v1alpha1_serviceuser.yaml

# 3. Watch them converge:
kubectl get organizations,projects,applications,serviceusers
```

Generated credentials (OIDC/API client secrets, service-user keys/PATs) are
written to a Secret owned by the resource in its namespace.

### Domain verification

When an `Organization` declares custom `domains`, the operator adds them and
publishes the required challenge under `.status.domains[]`
(`validationType` + `validationToken`). Create the corresponding DNS/HTTP
record; the operator polls until the domain is verified and then sets the
`primaryDomain` as primary.

## Development

```sh
make manifests   # regenerate CRDs + RBAC from kubebuilder markers
make generate    # regenerate DeepCopy methods
make build       # build the manager binary
make test        # run the controller tests (fake client; no cluster needed)
```
