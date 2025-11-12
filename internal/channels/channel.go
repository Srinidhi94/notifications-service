package channels

import (
	"context"
	"notifications-service/internal/models"
)

// ChannelSender defines the interface for all notification delivery channels.
// Each channel (email, SMS, in-app) must implement this interface.
// This design allows easy addition of new channels without modifying existing code.
type ChannelSender interface {
	// Send delivers a notification to a recipient via this channel.
	// Returns error if delivery fails.
	Send(ctx context.Context, recipient *models.Recipient, content *models.RenderedContent) error
	
	// GetChannelType returns the channel identifier (e.g., "email", "sms", "in-app").
	GetChannelType() string
}

// ChannelRegistry manages available notification channels.
// Maps channel names to their sender implementations.
type ChannelRegistry map[string]ChannelSender

// NewChannelRegistry creates a new registry with all available channels.
// In MVP, all channels are mocked implementations.
func NewChannelRegistry() ChannelRegistry {
	return ChannelRegistry{
		models.ChannelEmail: NewEmailSender(),
		models.ChannelSMS:   NewSMSSender(),
		models.ChannelInApp: NewInAppSender(),
	}
}

// GetSender retrieves a channel sender by name.
// Returns nil if channel not found.
func (r ChannelRegistry) GetSender(channel string) ChannelSender {
	return r[channel]
}

// GetAvailableChannels returns a list of all registered channel names.
func (r ChannelRegistry) GetAvailableChannels() []string {
	channels := make([]string, 0, len(r))
	for name := range r {
		channels = append(channels, name)
	}
	return channels
}
