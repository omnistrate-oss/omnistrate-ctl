package dataaccess

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/config"
	"github.com/pkg/errors"
)

// The service provider control plane API (custom API domain) endpoints are not
// yet in the published OpenAPI spec, so the SDK has no client for them. These
// functions call the REST API directly; switch them to the SDK client once the
// endpoints are published (omnistrate/tasks#3777).

const customAPIDomainPath = "/2022-09-01-00/serviceprovider-controlplane-api"

// ErrCustomAPIDomainNotFound is returned when the provider has no custom API domain.
var ErrCustomAPIDomainNotFound = errors.New("no custom API domain found")

type CustomAPIDomainTXTChallenge struct {
	RecordName  string `json:"recordName,omitempty"`
	RecordType  string `json:"recordType,omitempty"`
	RecordValue string `json:"recordValue,omitempty"`
}

type CustomAPIDomainPlacement struct {
	AccountConfigID string `json:"accountConfigId,omitempty"`
	RegionID        string `json:"regionId,omitempty"`
	HostClusterID   string `json:"hostClusterId,omitempty"`
}

type CustomAPIDomainTrafficDNS struct {
	TrafficDNSTarget string `json:"trafficDnsTarget,omitempty"`
	RecordType       string `json:"recordType,omitempty"`
}

// CustomAPIDomain is the ServiceProviderControlPlaneAPI resource.
type CustomAPIDomain struct {
	ID              string                       `json:"id,omitempty"`
	Hostname        string                       `json:"hostname,omitempty"`
	Status          string                       `json:"status,omitempty"`
	TXTChallenge    *CustomAPIDomainTXTChallenge `json:"txtChallenge,omitempty"`
	Placement       *CustomAPIDomainPlacement    `json:"placement,omitempty"`
	TrafficDNS      *CustomAPIDomainTrafficDNS   `json:"trafficDns,omitempty"`
	LastOperationID string                       `json:"lastOperationId,omitempty"`
	CreatedAt       string                       `json:"createdAt,omitempty"`
	UpdatedAt       string                       `json:"updatedAt,omitempty"`
}

// CustomAPIDomainOperation is the ControlPlaneAPIOperation resource.
type CustomAPIDomainOperation struct {
	ID                string `json:"id,omitempty"`
	ControlPlaneAPIID string `json:"controlPlaneApiId,omitempty"`
	Type              string `json:"type,omitempty"`
	Status            string `json:"status,omitempty"`
	ErrorMessage      string `json:"errorMessage,omitempty"`
	CreatedAt         string `json:"createdAt,omitempty"`
	UpdatedAt         string `json:"updatedAt,omitempty"`
	CompletedAt       string `json:"completedAt,omitempty"`
}

// CreateCustomAPIDomain requests a custom API domain for the provider. It is
// sent once without retries: a replayed create would report a false conflict.
func CreateCustomAPIDomain(ctx context.Context, token, hostname string) (*CustomAPIDomain, error) {
	body, err := json.Marshal(map[string]string{"hostname": hostname})
	if err != nil {
		return nil, err
	}
	result := &CustomAPIDomain{}
	if err = doCustomAPIDomainRequest(ctx, getNonRetryingHttpClient(), token, http.MethodPost, customAPIDomainPath, body, http.StatusAccepted, result); err != nil {
		return nil, err
	}
	return result, nil
}

// DescribeCustomAPIDomain returns the provider's custom API domain, or
// ErrCustomAPIDomainNotFound when none exists.
func DescribeCustomAPIDomain(ctx context.Context, token string) (*CustomAPIDomain, error) {
	result := &CustomAPIDomain{}
	if err := doCustomAPIDomainRequest(ctx, getRetryableHttpClient(), token, http.MethodGet, customAPIDomainPath, nil, http.StatusOK, result); err != nil {
		return nil, err
	}
	return result, nil
}

// DeleteCustomAPIDomain starts deletion of the custom API domain and returns it
// in DELETING state with the DELETE operation ID.
func DeleteCustomAPIDomain(ctx context.Context, token, id string) (*CustomAPIDomain, error) {
	result := &CustomAPIDomain{}
	path := customAPIDomainPath + "/" + url.PathEscape(id)
	if err := doCustomAPIDomainRequest(ctx, getRetryableHttpClient(), token, http.MethodDelete, path, nil, http.StatusAccepted, result); err != nil {
		return nil, err
	}
	return result, nil
}

// DescribeCustomAPIDomainOperation returns one CREATE, DELETE or UPGRADE operation.
func DescribeCustomAPIDomainOperation(ctx context.Context, token, id, operationID string) (*CustomAPIDomainOperation, error) {
	result := &CustomAPIDomainOperation{}
	path := customAPIDomainPath + "/" + url.PathEscape(id) + "/operation/" + url.PathEscape(operationID)
	if err := doCustomAPIDomainRequest(ctx, getRetryableHttpClient(), token, http.MethodGet, path, nil, http.StatusOK, result); err != nil {
		return nil, err
	}
	return result, nil
}

func doCustomAPIDomainRequest(
	ctx context.Context,
	client *http.Client,
	token, method, path string,
	body []byte,
	wantStatus int,
	result any,
) error {
	requestURL := fmt.Sprintf("%s://%s%s", config.GetHostScheme(), config.GetHost(), path)
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, requestURL, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", config.GetUserAgent())
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusNotFound && method == http.MethodGet && path == customAPIDomainPath {
		return ErrCustomAPIDomainNotFound
	}
	if resp.StatusCode != wantStatus {
		return customAPIDomainError(resp.StatusCode, respBody)
	}
	if err = json.Unmarshal(respBody, result); err != nil {
		return errors.Wrap(err, "failed to decode custom API domain response")
	}
	return nil
}

// customAPIDomainError formats an API error the same way handleV1Error does
// for SDK errors: "<name>\nDetail: <message>".
func customAPIDomainError(statusCode int, body []byte) error {
	var apiErr struct {
		Name    string `json:"name"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &apiErr); err == nil && apiErr.Name != "" {
		return fmt.Errorf("%s\nDetail: %s", apiErr.Name, apiErr.Message)
	}
	return fmt.Errorf("%d %s\nDetail: %s", statusCode, http.StatusText(statusCode), strings.TrimSpace(string(body)))
}
