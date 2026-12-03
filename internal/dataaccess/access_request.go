package dataaccess

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
	openapiclientfleet "github.com/omnistrate-oss/omnistrate-sdk-go/fleet"
)

// CreateAccessRequestRequest contains the inputs for creating or reusing an access request.
type CreateAccessRequestRequest struct {
	DeploymentCellID string  `json:"deploymentCellId"`
	Role             string  `json:"role"`
	Reason           *string `json:"reason,omitempty"`
}

// ListAccessRequestsOptions contains optional access-request filters.
type ListAccessRequestsOptions struct {
	Statuses       []string
	IncludeDeleted bool
}

// ApproveAccessRequestRequest contains optional manual approval settings.
type ApproveAccessRequestRequest struct {
	DurationMinutes *int `json:"durationMinutes,omitempty"`
}

// AccessRequestAPIError preserves the HTTP and API error details returned by
// access-request endpoints while retaining the existing customer-facing text.
type AccessRequestAPIError struct {
	StatusCode int
	Name       string
	Message    string
}

func (e *AccessRequestAPIError) Error() string {
	if e.Name != "" && e.Message != "" {
		return fmt.Sprintf("%s\nDetail: %s", e.Name, e.Message)
	}
	if e.Message != "" {
		return fmt.Sprintf("access request API returned %d: %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("access request API returned %d", e.StatusCode)
}

// IsAccessRequestNotFound reports whether the access-request API returned 404.
func IsAccessRequestNotFound(err error) bool {
	var apiError *AccessRequestAPIError
	return errors.As(err, &apiError) && apiError.StatusCode == http.StatusNotFound
}

func handleAccessRequestError(response *http.Response, err error) error {
	if err == nil {
		return nil
	}

	statusCode := 0
	if response != nil {
		statusCode = response.StatusCode
	}

	var serviceErr *openapiclientfleet.GenericOpenAPIError
	if !errors.As(err, &serviceErr) {
		return err
	}

	if apiError, ok := serviceErr.Model().(openapiclientfleet.Error); ok {
		return &AccessRequestAPIError{
			StatusCode: statusCode,
			Name:       apiError.Name,
			Message:    apiError.Message,
		}
	}

	body := strings.TrimSpace(string(serviceErr.Body()))
	if statusCode >= http.StatusBadRequest {
		var apiError struct {
			Name    string `json:"name"`
			Message string `json:"message"`
		}
		if json.Unmarshal(serviceErr.Body(), &apiError) == nil && apiError.Message != "" {
			return &AccessRequestAPIError{StatusCode: statusCode, Name: apiError.Name, Message: apiError.Message}
		}
		return &AccessRequestAPIError{StatusCode: statusCode, Message: body}
	}
	if body == "" || body == "null" {
		return fmt.Errorf("access request API returned %d without a JSON result", statusCode)
	}
	return fmt.Errorf("failed to decode access request API response: %w", err)
}

func convertAccessRequest(result *openapiclientfleet.AccessRequest) (*model.AccessRequest, error) {
	if result == nil {
		return nil, fmt.Errorf("access request API returned 200 without a JSON result")
	}
	return convertSDKResult[model.AccessRequest](result)
}

// CreateAccessRequest creates or reuses an access request for a deployment cell.
func CreateAccessRequest(ctx context.Context, token string, request CreateAccessRequestRequest) (*model.AccessRequest, error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	sdkRequest := openapiclientfleet.NewCreateAccessRequestRequest2(request.DeploymentCellID, request.Role)
	sdkRequest.Reason = request.Reason

	result, response, err := getFleetClient().AccessRequestsApiAPI.
		AccessRequestsApiCreateAccessRequest(ctxWithToken).
		CreateAccessRequestRequest2(*sdkRequest).
		Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleAccessRequestError(response, err)
	}
	return convertAccessRequest(result)
}

// DescribeAccessRequest returns one access request by ID.
func DescribeAccessRequest(ctx context.Context, token, accessRequestID string) (*model.AccessRequest, error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	result, response, err := getFleetClient().AccessRequestsApiAPI.
		AccessRequestsApiDescribeAccessRequest(ctxWithToken, accessRequestID).
		Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleAccessRequestError(response, err)
	}
	return convertAccessRequest(result)
}

// ListAccessRequests lists access requests visible to the authenticated organization.
func ListAccessRequests(ctx context.Context, token string, options ListAccessRequestsOptions) (*model.AccessRequestList, error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	request := getFleetClient().AccessRequestsApiAPI.AccessRequestsApiListAccessRequests(ctxWithToken)
	if len(options.Statuses) > 0 {
		request = request.Statuses(options.Statuses)
	}
	if options.IncludeDeleted {
		request = request.IncludeDeleted(true)
	}

	result, response, err := request.Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleAccessRequestError(response, err)
	}
	return convertSDKResult[model.AccessRequestList](result)
}

// ApproveAccessRequest approves a pending request, optionally overriding the default duration.
func ApproveAccessRequest(ctx context.Context, token, accessRequestID string, request ApproveAccessRequestRequest) (*model.AccessRequest, error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	sdkRequest := openapiclientfleet.NewApproveAccessRequestRequest2()
	if request.DurationMinutes != nil {
		sdkRequest.SetDurationMinutes(int64(*request.DurationMinutes))
	}

	result, response, err := getFleetClient().AccessRequestsApiAPI.
		AccessRequestsApiApproveAccessRequest(ctxWithToken, accessRequestID).
		ApproveAccessRequestRequest2(*sdkRequest).
		Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleAccessRequestError(response, err)
	}
	return convertAccessRequest(result)
}

// DenyAccessRequest denies a pending access request.
func DenyAccessRequest(ctx context.Context, token, accessRequestID string) (*model.AccessRequest, error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	result, response, err := getFleetClient().AccessRequestsApiAPI.
		AccessRequestsApiDenyAccessRequest(ctxWithToken, accessRequestID).
		Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleAccessRequestError(response, err)
	}
	return convertAccessRequest(result)
}

// RevokeAccessRequest revokes an approved access request.
func RevokeAccessRequest(ctx context.Context, token, accessRequestID string) (*model.AccessRequest, error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	result, response, err := getFleetClient().AccessRequestsApiAPI.
		AccessRequestsApiRevokeAccessRequest(ctxWithToken, accessRequestID).
		Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleAccessRequestError(response, err)
	}
	return convertAccessRequest(result)
}

// IsKubeConfigAccessRequestError reports whether kubeconfig issuance was blocked
// by access-request state rather than by an unrelated authorization failure.
func IsKubeConfigAccessRequestError(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "access request")
}

// IsKubeConfigAccessRequestPendingError reports whether kubeconfig issuance is
// temporarily blocked while an automatic access request finishes approval.
func IsKubeConfigAccessRequestPendingError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "access request") && strings.Contains(message, "not approved")
}

// IsManualAccessReasonRequiredError reports whether creating a MANUAL request
// requires the caller to provide a nonblank reason.
func IsManualAccessReasonRequiredError(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "manual access requires a nonblank reason")
}
