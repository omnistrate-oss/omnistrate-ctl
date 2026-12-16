## omnistrate-ctl auth status

Show the current authentication status

### Synopsis

The status command reports whether omnistrate-ctl is authenticated, which
credentials it uses, and the user and organization they belong to.

The command checks the credentials stored by 'omnistrate-ctl login' first. When
the stored access token has expired and a refresh token is stored, the command
refreshes the access token and saves it, in the same way as any other command.
When no stored credentials are usable and OMNISTRATE_API_KEY is set, the command
checks the API key without saving a token.

The command never prompts for a login. It exits with status 0 when the
credentials are valid and with status 1 otherwise.

```
omnistrate-ctl auth status [flags]
```

### Examples

```
# Show the current authentication status
omnistrate-ctl auth status

# Show the status as JSON
omnistrate-ctl auth status -o json
```

### Options

```
  -h, --help   help for status
```

### Options inherited from parent commands

```
  -o, --output string   Output format (text|table|json) (default "table")
  -v, --version         Print the version number of omnistrate-ctl
```

### SEE ALSO

* [omnistrate-ctl auth](omnistrate-ctl_auth.md)	 - Inspect authentication state

