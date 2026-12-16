## omnistrate-ctl

Manage your Omnistrate SaaS from the command line

### Synopsis


Omnistrate CTL is the command line interface to build, manage, and operate software or agent
distributions anywhere - across clouds, regions, customer-controlled environments, and on-premises -
using Omnistrate platform.

Key Features:
- Build your software or agent distributions: Create service plan from code, docker images, docker
compose, helm, terraform and more.
- Debug and Test your service deployments: Easily debug and test your service deployments in your
development environment.
- Automate your CI/CD pipelines: Integrate Omnistrate CTL into your CI/CD pipelines to automate the
build, deployment, and management of your service plans.
- Operate at Scale: Manage large-scale deployments with robust tools and automation.

Resources:
- Getting Started: https://docs.omnistrate.com/getting-started/
- Quick Start: https://docs.omnistrate.com/getting-started/getting-started-with-ctl/
- AI Agent Setup: https://docs.omnistrate.com/getting-started/mcp-server/
- CTL Manual: https://ctl.omnistrate.cloud/

Available Commands:



```
omnistrate-ctl [flags]
```

### Options

```
  -h, --help            help for omnistrate-ctl
  -o, --output string   Output format (text|table|json) (default "table")
  -v, --version         Print the version number of omnistrate-ctl
```

### SEE ALSO

* [omnistrate-ctl access-request](omnistrate-ctl_access-request.md)	 - Manage deployment-cell access requests
* [omnistrate-ctl account](omnistrate-ctl_account.md)	 - Manage your Cloud Provider Accounts
* [omnistrate-ctl agent](omnistrate-ctl_agent.md)	 - Manage AI agent configurations and skills
* [omnistrate-ctl alarms](omnistrate-ctl_alarms.md)	 - Manage alarms and notification channels
* [omnistrate-ctl audit](omnistrate-ctl_audit.md)	 - Audit events and logging management
* [omnistrate-ctl auth](omnistrate-ctl_auth.md)	 - Inspect authentication state
* [omnistrate-ctl build](omnistrate-ctl_build.md)	 - Build Services from image, compose spec or service plan spec
* [omnistrate-ctl build-from-repo](omnistrate-ctl_build-from-repo.md)	 - Build Service from Git Repository
* [omnistrate-ctl cost](omnistrate-ctl_cost.md)	 - Manage cost analytics for your services
* [omnistrate-ctl custom-network](omnistrate-ctl_custom-network.md)	 - List and describe custom networks of your customers
* [omnistrate-ctl customer](omnistrate-ctl_customer.md)	 - Manage customer portal users
* [omnistrate-ctl deploy](omnistrate-ctl_deploy.md)	 - Build or update a service and deploy or upgrade an instance
* [omnistrate-ctl deployment-cell](omnistrate-ctl_deployment-cell.md)	 - Manage Deployment Cells
* [omnistrate-ctl docs](omnistrate-ctl_docs.md)	 - Search and access documentation
* [omnistrate-ctl domain](omnistrate-ctl_domain.md)	 - Manage Customer Domains for your service
* [omnistrate-ctl environment](omnistrate-ctl_environment.md)	 - Manage Service Environments for your service
* [omnistrate-ctl helm](omnistrate-ctl_helm.md)	 - Manage Helm Charts for your service
* [omnistrate-ctl instance](omnistrate-ctl_instance.md)	 - Manage Instance Deployments for your service
* [omnistrate-ctl login](omnistrate-ctl_login.md)	 - Log in to the Omnistrate platform
* [omnistrate-ctl logout](omnistrate-ctl_logout.md)	 - Logout and revoke refresh token
* [omnistrate-ctl managed-artifact](omnistrate-ctl_managed-artifact.md)	 - Manage Base Amenities artifact releases
* [omnistrate-ctl mcp](omnistrate-ctl_mcp.md)	 - MCP server management
* [omnistrate-ctl operations](omnistrate-ctl_operations.md)	 - Operations and health monitoring commands
* [omnistrate-ctl refresh](omnistrate-ctl_refresh.md)	 - Refresh the access token using the stored refresh token
* [omnistrate-ctl revoke-token](omnistrate-ctl_revoke-token.md)	 - Revoke the stored refresh token
* [omnistrate-ctl secret](omnistrate-ctl_secret.md)	 - Manage secrets
* [omnistrate-ctl service](omnistrate-ctl_service.md)	 - Manage Services for your account
* [omnistrate-ctl service-plan](omnistrate-ctl_service-plan.md)	 - Manage Service Plans for your service
* [omnistrate-ctl snapshot](omnistrate-ctl_snapshot.md)	 - Manage instance snapshots and backups
* [omnistrate-ctl subscription](omnistrate-ctl_subscription.md)	 - Manage Customer Subscriptions for your service
* [omnistrate-ctl upgrade](omnistrate-ctl_upgrade.md)	 - Upgrade Instance Deployments to a newer or older version
* [omnistrate-ctl workflow](omnistrate-ctl_workflow.md)	 - Manage service workflows

