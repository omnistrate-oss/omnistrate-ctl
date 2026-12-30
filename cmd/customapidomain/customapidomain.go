package customapidomain

import (
	"fmt"
	"strings"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
	"github.com/spf13/cobra"
)

// Cmd is hidden until the management API is published (omnistrate/tasks#3777).
var Cmd = &cobra.Command{
	Use:   "custom-api-domain [operation] [flags]",
	Short: "Manage the custom API domain for your organization",
	Long: `This command helps you manage the custom API domain for your organization.
A custom API domain serves the Omnistrate API on a hostname you own, such as api.example.com. Each organization can have one.
Omnistrate verifies ownership with a DNS TXT record, deploys the API endpoint, and then asks you to point the hostname at it.`,
	Run:          run,
	Hidden:       true,
	SilenceUsage: true,
}

func init() {
	Cmd.AddCommand(createCmd)
	Cmd.AddCommand(describeCmd)
	Cmd.AddCommand(deleteCmd)
}

func run(cmd *cobra.Command, args []string) {
	err := cmd.Help()
	if err != nil {
		return
	}
}

// toModel flattens the API resource and its last operation for display.
func toModel(domain *dataaccess.CustomAPIDomain, operation *dataaccess.CustomAPIDomainOperation) model.CustomAPIDomain {
	result := model.CustomAPIDomain{
		ID:              domain.ID,
		Hostname:        domain.Hostname,
		Status:          domain.Status,
		LastOperationID: domain.LastOperationID,
		CreatedAt:       domain.CreatedAt,
		UpdatedAt:       domain.UpdatedAt,
	}
	if domain.TXTChallenge != nil {
		result.TXTRecordName = domain.TXTChallenge.RecordName
		result.TXTRecordValue = domain.TXTChallenge.RecordValue
	}
	if domain.TrafficDNS != nil {
		result.TrafficDNSRecordType = domain.TrafficDNS.RecordType
		result.TrafficDNSTarget = domain.TrafficDNS.TrafficDNSTarget
	}
	if domain.Placement != nil {
		result.AccountConfigID = domain.Placement.AccountConfigID
		result.RegionID = domain.Placement.RegionID
		result.HostClusterID = domain.Placement.HostClusterID
	}
	if operation != nil {
		result.LastOperationType = operation.Type
		result.LastOperationStatus = operation.Status
		result.LastOperationError = operation.ErrorMessage
	}
	return result
}

// nextSteps returns the DNS records the provider still has to publish, or an
// empty string when there is nothing for them to do.
func nextSteps(domain *dataaccess.CustomAPIDomain) string {
	if domain.Status == "READY" || domain.Status == "DELETING" || domain.Status == "FAILED" {
		return ""
	}
	steps := make([]string, 0, 2)
	if domain.TXTChallenge != nil && domain.TXTChallenge.RecordName != "" {
		recordType := domain.TXTChallenge.RecordType
		if recordType == "" {
			recordType = "TXT"
		}
		steps = append(steps, fmt.Sprintf("Publish a %s record named %s with value %q to prove you own %s.",
			recordType, domain.TXTChallenge.RecordName, domain.TXTChallenge.RecordValue, domain.Hostname))
	}
	if domain.TrafficDNS != nil && domain.TrafficDNS.TrafficDNSTarget != "" {
		recordType := domain.TrafficDNS.RecordType
		if recordType == "" {
			recordType = "CNAME"
		}
		steps = append(steps, fmt.Sprintf("Publish a %s record for %s pointing to %s.",
			recordType, domain.Hostname, domain.TrafficDNS.TrafficDNSTarget))
	}
	if len(steps) == 0 {
		return ""
	}
	return strings.Join(steps, "\n") + "\nRun 'omnistrate-ctl custom-api-domain describe' to track progress."
}
