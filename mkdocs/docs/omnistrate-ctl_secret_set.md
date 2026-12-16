## omnistrate-ctl secret set

Set an environment secret

### Synopsis

This command helps you create or update a secret for a specific environment type.

```
omnistrate-ctl secret set [environment-type] [secret-name] [secret-value] [flags]
```

### Examples

```
# Set a secret for dev environment
omnistrate-ctl secret set dev my-secret my-value

# Set a secret for prod environment
omnistrate-ctl secret set prod db-password secret123

# Read the value from a file (keeps it out of shell history and process listings)
omnistrate-ctl secret set dev backup-key --value-file ./key.pem

# Read the value from stdin
cat ./key.pem | omnistrate-ctl secret set dev backup-key --value-stdin
```

### Options

```
  -h, --help                help for set
      --value-file string   Read the secret value from this file instead of the command line
      --value-stdin         Read the secret value from stdin instead of the command line
```

### Options inherited from parent commands

```
  -o, --output string   Output format (text|table|json) (default "table")
  -v, --version         Print the version number of omnistrate-ctl
```

### SEE ALSO

* [omnistrate-ctl secret](omnistrate-ctl_secret.md)	 - Manage secrets

