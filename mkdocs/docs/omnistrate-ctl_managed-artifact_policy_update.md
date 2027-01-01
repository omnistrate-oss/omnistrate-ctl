## omnistrate-ctl managed-artifact policy update

Update a managed artifact release policy

### Synopsis

Update automatic managed artifact release adoption and private sync mode for one Base Amenities environment and cloud provider.

Enabling auto-upgrade clears a stored release pin; the template then follows the
newest READY release. Disabling auto-upgrade pins the release set by
--preferred-bundle-version; if the flag is omitted, it keeps the stored pin or pins
the newest READY release. Only a release that is READY for the organization can be
pinned. The output shows the pinned release as effectiveBundleVersion. The CLI
forwards the requested policy for every supported cloud provider and leaves
authorization and readiness checks to the Omnistrate API.

--manual-sync=true makes private managed artifact syncs for this environment and
cloud provider MANUAL: the platform does not copy artifacts, and the customer
populates their private ECR or Artifact Registry from the sync's manual copy plan (for example with
'managed-artifact sync copy') and then runs 'managed-artifact sync refresh-status'.
This is the only setting that makes a sync MANUAL. With --manual-sync=false, a
target whose account disables automatic private artifact publication, or whose
copy is denied, ends FAILED. Omit --manual-sync to keep the stored value (false by
default).

Manual sync cannot be combined with auto-upgrade: --manual-sync=true needs
--auto-upgrade=false. While manual sync is stored, --auto-upgrade=true is rejected
unless the same command passes --manual-sync=false. With manual sync,
--auto-upgrade=false and no READY release to pin, the template stays unpinned: host
clusters use the newest published release from public managed artifacts until a
release you copy is READY. Without manual sync, that case is rejected.
--manual-sync applies to syncs claimed or created after the update. Existing
MANUAL syncs stay MANUAL until reconciled ('managed-artifact sync reconcile').

Requires the root, admin, or editor role.

```
omnistrate-ctl managed-artifact policy update [flags]
```

### Examples

```
omnistrate-ctl managed-artifact policy update --environment-type prod --cloud-provider aws --auto-upgrade=true
omnistrate-ctl managed-artifact policy update --environment-type prod --cloud-provider aws --auto-upgrade=false --preferred-bundle-version r0000020
omnistrate-ctl managed-artifact policy update --environment-type dev --cloud-provider byoc-onprem --auto-upgrade=false --preferred-bundle-version r0000294
omnistrate-ctl managed-artifact policy update --environment-type prod --cloud-provider aws --auto-upgrade=false --manual-sync=true
omnistrate-ctl managed-artifact policy update --environment-type prod --cloud-provider aws --auto-upgrade=true --manual-sync=false
```

### Options

```
      --auto-upgrade                      Automatically adopt the newest READY managed artifact release (required)
      --cloud-provider string             Cloud provider (aws, azure, gcp, nebius, oci, or byoc-onprem) (required)
      --environment-type string           Environment type (dev, qa, staging, canary, prod, private, or global) (required)
  -h, --help                              help for update
      --manual-sync                       Make private managed artifact syncs MANUAL (customer-populated from the manual copy plan); requires --auto-upgrade=false; omit to keep the stored value
      --preferred-bundle-version string   READY release to pin when auto-upgrade is disabled
```

### Options inherited from parent commands

```
  -o, --output string   Output format (text|table|json) (default "table")
  -v, --version         Print the version number of omnistrate-ctl
```

### SEE ALSO

* [omnistrate-ctl managed-artifact policy](omnistrate-ctl_managed-artifact_policy.md)	 - Manage Base Amenities release policy

