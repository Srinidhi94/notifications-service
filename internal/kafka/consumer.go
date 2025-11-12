package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"notifications-service/internal/models"
	"notifications-service/internal/services"

	"github.com/segmentio/kafka-go"
)

// Consumer reads notification events from Kafka and processes them.
type Consumer struct {
	reader       *kafka.Reader
	orchestrator services.Orchestrator
}

// NewConsumer creates a new Kafka consumer instance.
func NewConsumer(brokers []string, topic, groupID string, orchestrator services.Orchestrator) *Consumer {
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:  brokers,
		Topic:    topic,
		GroupID:  groupID,
		MinBytes: 10e3, // 10KB
		MaxBytes: 10e6, // 10MB
	})

	return &Consumer{
		reader:       reader,
		orchestrator: orchestrator,
	}
}

// Start begins consuming messages from Kafka.
// Runs in a loop until context is cancelled.
func (c *Consumer) Start(ctx context.Context) error {
	log.Printf("[KAFKA CONSUMER] Starting...")
	log.Printf("[KAFKA CONSUMER] Listening on topic: %s", c.reader.Config().Topic)

	for {
		select {
		case <-ctx.Done():
			log.Println("[KAFKA CONSUMER] Shutting down...")
			return c.reader.Close()
		default:
			message, err := c.reader.ReadMessage(ctx)
			if err != nil {
				if err == context.Canceled {
					return nil
				}
				log.Printf("[KAFKA CONSUMER] Error reading message: %v", err)
				continue
			}

			log.Printf("[KAFKA CONSUMER] ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
			log.Printf("[KAFKA CONSUMER] Received message from partition %d, offset %d",
				message.Partition, message.Offset)

			// Parse JSON into Event model
			var event models.Event
			if err := json.Unmarshal(message.Value, &event); err != nil {
				log.Printf("[KAFKA CONSUMER] ✗ Failed to parse event JSON: %v", err)
				log.Printf("[KAFKA CONSUMER] Raw message: %s", string(message.Value))
				continue
			}

			log.Printf("[KAFKA CONSUMER] Event ID: %s, Type: %s, Severity: %s",
				event.EventID, event.EventType, event.Severity)

			// Validate event
			if err := event.Validate(); err != nil {
				log.Printf("[KAFKA CONSUMER] ✗ Event validation failed: %v", err)
				continue
			}

			// Process event through orchestrator
			if err := c.orchestrator.ProcessEvent(ctx, &event); err != nil {
				log.Printf("[KAFKA CONSUMER] ✗ Failed to process event: %v", err)
				continue
			}

			log.Printf("[KAFKA CONSUMER] ✓ Successfully processed event: %s", event.EventID)
			log.Printf("[KAFKA CONSUMER] ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
		}
	}
}

// Close gracefully closes the Kafka consumer.
func (c *Consumer) Close() error {
	if c.reader != nil {
		log.Println("[KAFKA CONSUMER] Closing reader...")
		return c.reader.Close()
	}
	return nil
}

// PublishTestMessage is a helper function to publish test events to Kafka.
// Useful for testing and development.
func PublishTestMessage(ctx context.Context, brokers []string, topic string, event *models.Event) error {
	writer := &kafka.Writer{
		Addr:     kafka.TCP(brokers...),
		Topic:    topic,
		Balancer: &kafka.LeastBytes{},
	}
	defer writer.Close()

	// Marshal event to JSON
	eventJSON, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	// Write message to Kafka
	err = writer.WriteMessages(ctx, kafka.Message{
		Value: eventJSON,
	})
	if err != nil {
		return fmt.Errorf("failed to publish message: %w", err)
	}

	log.Printf("[KAFKA PRODUCER] Published event: %s", event.EventID)
	return nil
}
