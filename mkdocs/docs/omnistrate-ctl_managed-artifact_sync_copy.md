## omnistrate-ctl managed-artifact sync copy

Copy and optionally sign a MANUAL, FAILED, or DEPRECATED managed artifact sync

### Synopsis

Fetch the server-authored copy plan and copy every artifact by digest to the persisted destination prefix in the destination registry: a private ECR registry, or a GCP Artifact Registry (<location>-docker.pkg.dev/<project>, repository artifacts-system). Every artifact is staged first: in ECR under a staging tag, in Artifact Registry untagged by digest. The optional customer vetter then runs for every artifact, followed by the optional signer. Canonical and immutable version tags are published only after both hooks succeed for every artifact, and ECR staging tags are then removed. After a successful copy, the command asks the control plane to refresh the sync status and prints the result; use 'sync refresh-status' to request destination verification again.

ECR destinations use the AWS default credential chain or --aws-profile, and the command creates missing repositories. Artifact Registry destinations use your Docker credentials, for example after 'gcloud auth configure-docker <location>-docker.pkg.dev'; the identity needs roles/artifactregistry.writer on the artifacts-system repository, which onboarding creates, and --aws-profile is rejected.

Hooks run directly without a shell, receive one JSON object on stdin, and write their output to stderr. The JSON includes artifactKey, sourceRef, destinationRef (a staging tag for ECR, a digest for Artifact Registry), destinationDigest, destinationRegion, destinationRegistryKind (private-ecr or private-gcp-artifact-registry), and awsProfile. For ECR, hooks inherit AWS_PROFILE, AWS_REGION, and AWS_DEFAULT_REGION for the destination; with --aws-profile they also receive the profile's resolved credentials as AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY, and AWS_SESSION_TOKEN in place of any inherited AWS credential variables, so they authenticate as the same identity as the copy. For Artifact Registry, hooks authenticate on their own.

The sync must be MANUAL, or FAILED or DEPRECATED with a copy plan in 'sync describe'. A DEPRECATED sync's artifacts were removed from the destination by the registry cleanup. A FAILED or DEPRECATED sync keeps its status and recorded reason until verification finds every artifact, and then becomes READY.

Re-running the command is safe: artifacts whose version tag already references the planned digest are skipped, including their hooks. Source registries are read with local Docker credentials. Repository policies that grant other accounts pull access are not managed by this command.

```
omnistrate-ctl managed-artifact sync copy [flags]
```

### Examples

```
omnistrate-ctl managed-artifact sync copy --id spabs-123 --aws-profile customer-prod --vetter ./vet-artifact --signer ./sign-artifact
gcloud auth configure-docker us-central1-docker.pkg.dev && omnistrate-ctl managed-artifact sync copy --id spabs-456 --signer ./sign-artifact
```

### Options

```
      --aws-profile string   AWS shared-config profile for a private ECR destination account; rejected for Artifact Registry
  -h, --help                 help for copy
      --id string            Private MANUAL, FAILED, or DEPRECATED sync ID (spabs-*) (required)
      --signer string        Customer signing executable; receives one JSON object on stdin per artifact
      --vetter string        Customer vetting executable; receives one JSON object on stdin per staged artifact
```

### Options inherited from parent commands

```
  -o, --output string   Output format (text|table|json) (default "table")
  -v, --version         Print the version number of omnistrate-ctl
```

### SEE ALSO

* [omnistrate-ctl managed-artifact sync](omnistrate-ctl_managed-artifact_sync.md)	 - Inspect private artifact syncs and public ECR publications

