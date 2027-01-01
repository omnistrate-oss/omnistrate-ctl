# omnistrate-artifact-sync

`omnistrate-artifact-sync` is the standalone, open-source runner for a MANUAL
managed-artifact copy plan. It copies every artifact by digest into the exact
destination repository prefix selected by the control plane, so legacy and
current prefixes are both preserved.

Build it from this repository:

```sh
go build ./cmd/omnistrate-artifact-sync
```

Pass either the `manualCopyPlan` JSON object or the full managed-sync response:

```sh
omnistrate-artifact-sync \
  --plan manual-sync.json \
  --aws-profile customer-production \
  --vetter ./vet-artifact \
  --signer ./sign-artifact
```

The destination is either a private ECR registry or a GCP Artifact Registry,
in the plan's region:

- **Private ECR**: the AWS default credential chain, or `--aws-profile`, must be
  able to describe, create, push to, and untag repositories in that registry
  account.
- **GCP Artifact Registry** (`<location>-docker.pkg.dev/<project>`, repository
  `artifacts-system`): the copy uses your Docker credentials, for example after
  `gcloud auth configure-docker us-central1-docker.pkg.dev`. The identity needs
  `roles/artifactregistry.writer` on the `artifacts-system` repository, which
  onboarding creates; the tool creates no repositories. `--aws-profile` is
  rejected.

Source registries are read with the local Docker credential store. Only OCI
registry sources are supported.

Every artifact is staged first: in ECR under a staging tag, in Artifact Registry
untagged by digest, so nothing has to be untagged afterwards. The vetter and
signer are optional customer executables that run directly, without a shell.
The vetter runs for every staged artifact, then the signer runs for every staged
artifact. Each receives one JSON object on stdin with `artifactKey`,
`sourceRef`, `destinationRef` (a staging tag for ECR, a digest for Artifact
Registry), `destinationDigest`, `destinationRegion`, `destinationRegistryKind`
(`private-ecr` or `private-gcp-artifact-registry`), and `awsProfile`. Hook
output is written to stderr. For ECR the runner also sets `AWS_PROFILE`,
`AWS_REGION`, and `AWS_DEFAULT_REGION` for the hook process; with
`--aws-profile`, hooks also receive the profile's resolved credentials as
`AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, and `AWS_SESSION_TOKEN` in place
of any inherited AWS credential variables, so they authenticate as the same
identity as the copy. For Artifact Registry, hooks authenticate on their own.

The immutable digest alias and canonical version tag are published only after
both hooks succeed for every artifact; ECR staging tags are then removed. A
failed hook leaves staged images in place for inspection and returns a non-zero
exit status without publishing final tags. Re-running is safe: artifacts whose
version tag already references the planned digest are skipped, including their
hooks.

This standalone tool does not call the Omnistrate API. After it succeeds, ask
the control plane to verify the destination instead of waiting for periodic
reconciliation:

```sh
omnistrate-ctl managed-artifact sync refresh-status --id spabs-123
```

`omnistrate-ctl managed-artifact sync copy` performs this verification
automatically.

This tool does not manage repository policies. Grant pull access to any other
accounts that must consume the artifacts separately.
