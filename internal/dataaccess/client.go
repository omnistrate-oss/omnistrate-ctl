package dataaccess

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httputil"

	"github.com/hashicorp/go-retryablehttp"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/config"
	openapiclientfleet "github.com/omnistrate-oss/omnistrate-sdk-go/fleet"
	openapiclientv1 "github.com/omnistrate-oss/omnistrate-sdk-go/v1"
	"github.com/pkg/errors"
	"github.com/rs/zerolog/log"
)

// Configure registration api client
func getV1Client() *openapiclientv1.APIClient {
	return newV1Client(getRetryableHttpClient())
}

func getNonRetryingV1Client() *openapiclientv1.APIClient {
	return newV1Client(getNonRetryingHttpClient())
}

func newV1Client(httpClient *http.Client) *openapiclientv1.APIClient {
	configuration := openapiclientv1.NewConfiguration()
	configuration.Host = config.GetHost()
	configuration.Scheme = config.GetHostScheme()
	configuration.Debug = false                     // We set logging on the retryablehttp client
	configuration.UserAgent = config.GetUserAgent() // Set User-Agent header

	var servers openapiclientv1.ServerConfigurations
	for _, server := range configuration.Servers {
		server.URL = fmt.Sprintf("%s://%s", config.GetHostScheme(), config.GetHost())
		servers = append(servers, server)
	}
	configuration.Servers = servers

	configuration.HTTPClient = httpClient

	apiClient := openapiclientv1.NewAPIClient(configuration)

	return apiClient
}

func convertSDKResult[T any](source any) (*T, error) {
	if source == nil {
		return nil, fmt.Errorf("SDK result is empty")
	}
	data, err := json.Marshal(source)
	if err != nil {
		return nil, fmt.Errorf("failed to encode SDK result: %w", err)
	}
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return nil, fmt.Errorf("SDK result is empty")
	}

	var result T
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("failed to decode SDK result: %w", err)
	}
	return &result, nil
}

func handleV1Error(err error) error {
	if err != nil {
		var serviceErr *openapiclientv1.GenericOpenAPIError
		ok := errors.As(err, &serviceErr)
		if !ok {
			return err
		}
		apiError, ok := serviceErr.Model().(openapiclientv1.Error)
		if !ok {
			var fallbackError struct {
				Name    string `json:"name"`
				Message string `json:"message"`
			}
			if json.Unmarshal(serviceErr.Body(), &fallbackError) == nil && fallbackError.Message != "" {
				return fmt.Errorf("%s\nDetail: %s", fallbackError.Name, fallbackError.Message)
			}
			return fmt.Errorf("%s\nDetail: %s", serviceErr.Error(), string(serviceErr.Body()))
		}
		return fmt.Errorf("%s\nDetail: %s", apiError.Name, apiError.Message)
	}
	return err
}

// Configure fleet api client
func getFleetClient() *openapiclientfleet.APIClient {
	configuration := openapiclientfleet.NewConfiguration()
	configuration.Host = config.GetHost()
	configuration.Scheme = config.GetHostScheme()
	configuration.Debug = false                     // We set logging on the retryablehttp client
	configuration.UserAgent = config.GetUserAgent() // Set User-Agent header

	var servers openapiclientfleet.ServerConfigurations
	for _, server := range configuration.Servers {
		server.URL = fmt.Sprintf("%s://%s", config.GetHostScheme(), config.GetHost())
		servers = append(servers, server)
	}
	configuration.Servers = servers

	configuration.HTTPClient = getRetryableHttpClient()

	apiClient := openapiclientfleet.NewAPIClient(configuration)
	return apiClient
}

func handleFleetError(err error) error {
	if err != nil {
		var serviceErr *openapiclientfleet.GenericOpenAPIError
		ok := errors.As(err, &serviceErr)
		if !ok {
			return err
		}
		apiError, ok := serviceErr.Model().(openapiclientfleet.Error)
		if !ok {
			var fallbackError struct {
				Name    string `json:"name"`
				Message string `json:"message"`
			}
			if json.Unmarshal(serviceErr.Body(), &fallbackError) == nil && fallbackError.Message != "" {
				return fmt.Errorf("%s\nDetail: %s", fallbackError.Name, fallbackError.Message)
			}
			return fmt.Errorf("%s\nDetail: %s", serviceErr.Error(), string(serviceErr.Body()))
		}
		return fmt.Errorf("%s\nDetail: %s", apiError.Name, apiError.Message)
	}
	return err
}

// Configure retryable http client
// retryablehttp gives us automatic retries with exponential backoff.
func getRetryableHttpClient() *http.Client {
	return newHttpClient(config.GetRetryMax())
}

// getNonRetryingHttpClient sends each request exactly once. Use it for
// non-idempotent actions where a replay after an ambiguous failure could
// repeat the action or report a false conflict.
func getNonRetryingHttpClient() *http.Client {
	return newHttpClient(0)
}

func newHttpClient(retryMax int) *http.Client {
	// retryablehttp gives us automatic retries with exponential backoff.
	httpClient := retryablehttp.NewClient()
	// HTTP requests are logged at DEBUG level.
	httpClient.ErrorHandler = retryablehttp.PassthroughErrorHandler
	httpClient.CheckRetry = retryPolicy
	httpClient.Backoff = retryablehttp.DefaultBackoff
	httpClient.RetryWaitMin = config.GetRetryWaitMin()
	httpClient.RetryWaitMax = config.GetRetryWaitMax()
	httpClient.RetryMax = retryMax
	httpClient.HTTPClient.Timeout = config.GetClientTimeout()
	httpClient.Logger = NewLeveledLogger()
	httpClient.RequestLogHook = func(logger retryablehttp.Logger, req *http.Request, retryNumber int) {
		if config.IsDebugLogLevel() {
			dump, err := httputil.DumpRequestOut(req, true)
			if err != nil {
				log.Err(err).Msg("Failed to dump request")
			}
			log.Debug().Msgf("Request %s %s\n%s", req.Method, req.URL, dump)
		}
	}
	httpClient.ResponseLogHook = func(logger retryablehttp.Logger, res *http.Response) {
		if config.IsDebugLogLevel() {
			dump, err := httputil.DumpResponse(res, true)
			if err != nil {
				log.Err(err).Msg("Failed to dump response")
			}
			log.Debug().Msgf("Response %s\n%s", res.Status, dump)
		}
	}
	return httpClient.StandardClient()
}

// Used to transform the retryablehttp logger to a zerolog logger
type LeveledLogger struct {
	retryablehttp.LeveledLogger
}

func NewLeveledLogger() *LeveledLogger {
	return &LeveledLogger{}
}

func (l *LeveledLogger) Error(msg string, keysAndValues ...interface{}) {
	log.Error().Msgf(msg, keysAndValues...)
}

func (l *LeveledLogger) Debug(msg string, keysAndValues ...interface{}) {
	log.Debug().Msgf(msg, keysAndValues...)
}

func (l *LeveledLogger) Info(msg string, keysAndValues ...interface{}) {
	log.Info().Msgf(msg, keysAndValues...)
}

func (l *LeveledLogger) Warn(msg string, keysAndValues ...interface{}) {
	log.Warn().Msgf(msg, keysAndValues...)
}

func retryPolicy(ctx context.Context, resp *http.Response, err error) (bool, error) {
	shouldRetry, _ := retryablehttp.ErrorPropagatedRetryPolicy(ctx, resp, err)
	// Do not retry POST requests unless the response is a known transient gateway/rate-limit failure.
	if shouldRetry && resp != nil && resp.Request != nil && resp.Request.Method == http.MethodPost {
		if !isRetriablePostStatus(resp.StatusCode) {
			shouldRetry = false
		}
	}
	return shouldRetry, nil
}

func isRetriablePostStatus(statusCode int) bool {
	switch statusCode {
	case http.StatusTooManyRequests,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}
