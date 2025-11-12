package clients

import (
	"context"
	"fmt"
	"log"
	"notifications-service/internal/models"
	"time"
)

// mockUserServiceClient is a mock implementation of UserServiceClient for MVP demonstration.
// Returns hardcoded user data to simulate API responses.
// In production, replace this with an HTTP client that calls the actual User Service API.
type mockUserServiceClient struct {
	mockUsers map[string][]models.User // Mock data organized by orgID
}

// NewMockUserServiceClient creates a new mock User Service client with predefined test data.
// This is used for MVP demonstration purposes only.
func NewMockUserServiceClient() UserServiceClient {
	return &mockUserServiceClient{
		mockUsers: generateMockUsers(),
	}
}

// GetUsersByRoles retrieves users belonging to specified roles within an organization.
// Mock implementation returns hardcoded users that match the requested roles.
func (c *mockUserServiceClient) GetUsersByRoles(ctx context.Context, orgID string, roles []string) ([]models.User, error) {
	// Simulate API latency (~50ms network roundtrip)
	time.Sleep(50 * time.Millisecond)

	log.Printf("[MOCK USER SERVICE] GET /orgs/%s/users?roles=%v", orgID, roles)

	// Get all users for this organization
	allUsers, exists := c.mockUsers[orgID]
	if !exists {
		// Fallback to default org users if orgID not found
		allUsers = c.mockUsers["default"]
	}

	// Filter users who have any of the requested roles
	var matchedUsers []models.User
	for _, user := range allUsers {
		if hasAnyRole(user.Roles, roles) {
			matchedUsers = append(matchedUsers, user)
		}
	}

	log.Printf("[MOCK USER SERVICE] Found %d users matching roles %v", len(matchedUsers), roles)
	return matchedUsers, nil
}

// GetUserByID retrieves a specific user by ID within an organization.
// Mock implementation returns a hardcoded user if found.
func (c *mockUserServiceClient) GetUserByID(ctx context.Context, orgID string, userID string) (*models.User, error) {
	// Simulate API latency (~30ms network roundtrip)
	time.Sleep(30 * time.Millisecond)

	log.Printf("[MOCK USER SERVICE] GET /orgs/%s/users/%s", orgID, userID)

	// Get all users for this organization
	allUsers, exists := c.mockUsers[orgID]
	if !exists {
		allUsers = c.mockUsers["default"]
	}

	// Find user by ID
	for _, user := range allUsers {
		if user.UserID == userID {
			log.Printf("[MOCK USER SERVICE] Found user: %s (%s)", user.Name, user.Email)
			return &user, nil
		}
	}

	return nil, fmt.Errorf("user not found: %s", userID)
}

// GetUsersByIDs retrieves multiple users by their IDs within an organization.
// Mock implementation returns hardcoded users that match the requested IDs.
func (c *mockUserServiceClient) GetUsersByIDs(ctx context.Context, orgID string, userIDs []string) ([]models.User, error) {
	// Simulate API latency (~40ms network roundtrip)
	time.Sleep(40 * time.Millisecond)

	log.Printf("[MOCK USER SERVICE] GET /orgs/%s/users (batch: %d users)", orgID, len(userIDs))

	// Get all users for this organization
	allUsers, exists := c.mockUsers[orgID]
	if !exists {
		allUsers = c.mockUsers["default"]
	}

	// Filter users by IDs
	var matchedUsers []models.User
	for _, user := range allUsers {
		for _, requestedID := range userIDs {
			if user.UserID == requestedID {
				matchedUsers = append(matchedUsers, user)
				break
			}
		}
	}

	log.Printf("[MOCK USER SERVICE] Returned %d users", len(matchedUsers))
	return matchedUsers, nil
}

// hasAnyRole checks if a user has any of the specified roles.
// Helper function for role-based filtering.
func hasAnyRole(userRoles []string, requestedRoles []string) bool {
	for _, userRole := range userRoles {
		for _, requestedRole := range requestedRoles {
			if userRole == requestedRole {
				return true
			}
		}
	}
	return false
}

// generateMockUsers creates predefined test users for different organizations.
// Returns a map of orgID to user slices with realistic test data.
func generateMockUsers() map[string][]models.User {
	return map[string][]models.User{
		"default": {
			{
				UserID: "user-admin-001",
				Email:  "admin@widefield-customer.com",
				Phone:  "+1-555-0100",
				Name:   "Alice Admin",
				Roles:  []string{"admin", "security_officer"},
				NotificationPreferences: models.NotificationPreferences{
					Channels:     []string{models.ChannelEmail, models.ChannelInApp},
					DoNotDisturb: false,
					Timezone:     "America/New_York",
				},
			},
			{
				UserID: "user-admin-002",
				Email:  "bob.security@widefield-customer.com",
				Phone:  "+1-555-0101",
				Name:   "Bob Security",
				Roles:  []string{"admin", "security_officer"},
				NotificationPreferences: models.NotificationPreferences{
					Channels:     []string{models.ChannelEmail, models.ChannelSMS, models.ChannelInApp},
					DoNotDisturb: false,
					Timezone:     "America/Los_Angeles",
				},
			},
			{
				UserID: "user-member-001",
				Email:  "charlie.user@widefield-customer.com",
				Phone:  "+1-555-0102",
				Name:   "Charlie User",
				Roles:  []string{"member"},
				NotificationPreferences: models.NotificationPreferences{
					Channels:     []string{models.ChannelEmail},
					DoNotDisturb: false,
					Timezone:     "Europe/London",
				},
			},
		},
	}
}
