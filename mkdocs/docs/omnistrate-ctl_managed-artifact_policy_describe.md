## omnistrate-ctl managed-artifact policy describe

Describe a managed artifact release policy

### Synopsis

Describe the managed artifact release policy for one Base Amenities environment and cloud provider.

usesPublicArtifacts is true when no release is pinned and no release is READY,
so deployment cells use Omnistrate's public managed artifact repositories until
a release becomes READY. With manual sync, a release becomes READY once you copy
and verify it ('sync copy' or 'sync refresh-status'). A pinned release that is
not READY is not replaced by public artifacts, so usesPublicArtifacts is false
while a release is pinned.

```
omnistrate-ctl managed-artifact policy describe [flags]
```

### Examples

```
omnistrate-ctl managed-artifact policy describe --environment-type prod --cloud-provider aws
```

### Options

```
      --cloud-provider string     Cloud provider (aws, azure, gcp, nebius, oci, or byoc-onprem) (required)
      --environment-type string   Environment type (dev, qa, staging, canary, prod, private, or global) (required)
  -h, --help                      help for describe
```

### Options inherited from parent commands

```
  -o, --output string   Output format (text|table|json) (default "table")
  -v, --version         Print the version number of omnistrate-ctl
```

### SEE ALSO

* [omnistrate-ctl managed-artifact policy](omnistrate-ctl_managed-artifact_policy.md)	 - Manage Base Amenities release policy

