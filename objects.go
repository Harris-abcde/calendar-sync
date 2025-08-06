package main

import (
	"time"

	"github.com/google/uuid"
	// "gorm.io/gorm"
)

type EventType string
type EventStatus string

const (
	GroupSession EventType = "group_session"
	OneOnOne     EventType = "one_on_one"
	Workshop     EventType = "workshop"
)

const (
	Active    EventStatus = "active"
	Cancelled EventStatus = "cancelled"
)

type Event struct {
    ID            uuid.UUID   `gorm:"type:uuid;primaryKey;default:uuid_generate_v4()"`
    Name          string      `gorm:""`  // Removed not null
    Email         string      `gorm:""`  // Removed not null
    CreatedAt     time.Time   `gorm:"autoCreateTime"`
    ProfileID     uuid.UUID   `gorm:"type:uuid;not null"`
    Title         string      `gorm:"not null"`
    StartTime     time.Time   `gorm:"not null"`
    EndTime       time.Time   `gorm:"not null"`
    Venue         string      `gorm:"not null"`
    Description   string      `gorm:""`
    GoogleEventID string      `gorm:""`
    GoogleMeetURL string      `gorm:""`
    Type          EventType   `gorm:"type:varchar(20);not null"`
    Status        EventStatus `gorm:"type:varchar(20);not null;default:'active'"`
}

type ProfileOAuthCredentials struct {
	ID           uint      `gorm:"primaryKey"`
	ProfileID    uuid.UUID `gorm:"type:uuid;uniqueIndex;not null"`
	AccessToken  string    `gorm:"not null"`
	RefreshToken string    `gorm:"not null"`
	TokenExpiry  time.Time `gorm:"not null"`
}

type EventRequest struct {
    ProfileID   uuid.UUID `json:"profile_id" validate:"required"`
    Title       string    `json:"title" validate:"required"`
    StartTime   string    `json:"start_time" validate:"required"`
    EndTime     string    `json:"end_time" validate:"required"`
    Venue       string    `json:"venue" validate:"required"`
    Description string    `json:"description"`
    Type        EventType `json:"type" validate:"required,oneof=group_session one_on_one workshop"`
    AddMeetLink bool      `json:"add_meet_link"`
    Name        string    `json:"name" validate:"required"`      // Add this
    Email       string    `json:"email" validate:"required,email"` // Add this
}

type OAuthConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
}