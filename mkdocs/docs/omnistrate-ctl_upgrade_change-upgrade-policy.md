## omnistrate-ctl upgrade change-upgrade-policy

Change the upgrade policy of a scheduled upgrade path

### Synopsis

Change the upgrade policy of an upgrade path that is scheduled for later and hasn't started. Settings you leave out keep their current values.

```
omnistrate-ctl upgrade change-upgrade-policy <upgrade-path-id> [flags]
```

### Examples

```
# Roll back instances whose upgrade fails in a scheduled upgrade path
omnistrate-ctl upgrade change-upgrade-policy upgrade-abcd1234 --service-id s-abcd1234 --product-tier-id pt-abcd1234 --upgrade-failure-policy AutoRollback

# Leave instances whose upgrade fails as they are (the default)
omnistrate-ctl upgrade change-upgrade-policy upgrade-abcd1234 --service-id s-abcd1234 --product-tier-id pt-abcd1234 --upgrade-failure-policy ManualRollForward
```

### Options

```
  -h, --help                            help for change-upgrade-policy
  -p, --product-tier-id string          Product tier ID (required)
  -s, --service-id string               Service ID (required)
      --upgrade-failure-policy string   What to do with an instance whose upgrade fails: ManualRollForward (default) leaves it failed, AutoRollback rolls it back to its previous version
```

### Options inherited from parent commands

```
  -o, --output string   Output format (text|table|json) (default "table")
  -v, --version         Print the version number of omnistrate-ctl
```

### SEE ALSO

* [omnistrate-ctl upgrade](omnistrate-ctl_upgrade.md)	 - Upgrade Instance Deployments to a newer or older version

