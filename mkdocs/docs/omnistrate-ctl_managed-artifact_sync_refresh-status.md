## omnistrate-ctl managed-artifact sync refresh-status

Verify a customer-populated MANUAL, FAILED, or DEPRECATED sync destination

### Synopsis

Refresh the status of one private MANUAL, FAILED, or DEPRECATED sync after the customer copies its artifacts. The control plane only verifies the existing destination and never starts a platform copy. A complete destination transitions to READY; an incomplete destination keeps its status with per-artifact results, and a FAILED or DEPRECATED sync also keeps its recorded reason. Requests for any other status are rejected.

```
omnistrate-ctl managed-artifact sync refresh-status [flags]
```

### Examples

```
omnistrate-ctl managed-artifact sync refresh-status --id spabs-123
```

### Options

```
  -h, --help        help for refresh-status
      --id string   Private MANUAL, FAILED, or DEPRECATED sync ID (spabs-*) (required)
```

### Options inherited from parent commands

```
  -o, --output string   Output format (text|table|json) (default "table")
  -v, --version         Print the version number of omnistrate-ctl
```

### SEE ALSO

* [omnistrate-ctl managed-artifact sync](omnistrate-ctl_managed-artifact_sync.md)	 - Inspect private artifact syncs and public ECR publications

