package model

// AuthStatus describes the authentication state reported by `auth status`.
type AuthStatus struct {
	LoggedIn           bool   `json:"logged_in"`
	AuthMethod         string `json:"auth_method"`
	Email              string `json:"email,omitempty"`
	Name               string `json:"name,omitempty"`
	UserID             string `json:"user_id,omitempty"`
	OrgName            string `json:"org_name,omitempty"`
	OrgID              string `json:"org_id,omitempty"`
	Role               string `json:"role,omitempty"`
	Plan               string `json:"plan,omitempty"`
	TokenExpiresAt     string `json:"token_expires_at,omitempty"`
	RefreshTokenStored bool   `json:"refresh_token_stored"`
	APIHost            string `json:"api_host"`
	ConfigFile         string `json:"config_file"`
	Message            string `json:"message,omitempty"`
}
