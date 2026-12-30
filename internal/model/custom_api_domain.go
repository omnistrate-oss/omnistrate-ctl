package model

type CustomAPIDomain struct {
	ID                   string `json:"id"`
	Hostname             string `json:"hostname"`
	Status               string `json:"status"`
	TXTRecordName        string `json:"txt_record_name,omitempty"`
	TXTRecordValue       string `json:"txt_record_value,omitempty"`
	TrafficDNSRecordType string `json:"traffic_dns_record_type,omitempty"`
	TrafficDNSTarget     string `json:"traffic_dns_target,omitempty"`
	AccountConfigID      string `json:"account_config_id,omitempty"`
	RegionID             string `json:"region_id,omitempty"`
	HostClusterID        string `json:"host_cluster_id,omitempty"`
	LastOperationID      string `json:"last_operation_id,omitempty"`
	LastOperationType    string `json:"last_operation_type,omitempty"`
	LastOperationStatus  string `json:"last_operation_status,omitempty"`
	LastOperationError   string `json:"last_operation_error,omitempty"`
	CreatedAt            string `json:"created_at,omitempty"`
	UpdatedAt            string `json:"updated_at,omitempty"`
}
