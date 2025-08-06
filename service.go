package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/calendar/v3"
	"google.golang.org/api/option"
	"gorm.io/gorm"
)

type CalendarService interface {
	SyncEventToGoogleCalendar(event *Event, addMeetLink bool) error
	DeleteEventFromGoogleCalendar(event *Event) error
	GetOAuthConfig() *oauth2.Config
	HandleOAuthCallback(code string) (*oauth2.Token, error)
	SaveToken(profileID uuid.UUID, token *oauth2.Token) error
}

type GoogleCalendarService struct {
	repo      Repository
	oauthConf *oauth2.Config
	ctx       context.Context
}

func NewGoogleCalendarService(repo Repository, envPath string) (*GoogleCalendarService, error) {
	if err := godotenv.Load(envPath); err != nil {
		return nil, fmt.Errorf("error loading .env file: %w", err)
	}

	requiredVars := []string{"GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET", "GOOGLE_REDIRECT_URL"}
	for _, v := range requiredVars {
		if os.Getenv(v) == "" {
			return nil, fmt.Errorf("missing required environment variable: %s", v)
		}
	}

	oauthConf := &oauth2.Config{
		ClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
		ClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
		RedirectURL:  os.Getenv("GOOGLE_REDIRECT_URL"),
		Scopes:       []string{calendar.CalendarScope},
		Endpoint:     google.Endpoint,
	}

	return &GoogleCalendarService{
		repo:      repo,
		oauthConf: oauthConf,
		ctx:       context.Background(),
	}, nil
}

func (s *GoogleCalendarService) GetOAuthConfig() *oauth2.Config {
	return s.oauthConf
}

func (s *GoogleCalendarService) HandleOAuthCallback(code string) (*oauth2.Token, error) {
    token, err := s.oauthConf.Exchange(s.ctx, code)
    if err != nil {
        var retrieveError *oauth2.RetrieveError
        if errors.As(err, &retrieveError) {
            log.Printf("OAuth exchange error details: %+v", retrieveError)
            log.Printf("Response body: %s", string(retrieveError.Body))
        }
        return nil, fmt.Errorf("token exchange failed: %w", err)
    }
    return token, nil
}

func (s *GoogleCalendarService) SaveToken(profileID uuid.UUID, token *oauth2.Token) error {
	creds := &ProfileOAuthCredentials{
		ProfileID:    profileID,
		AccessToken:  token.AccessToken,
		RefreshToken: token.RefreshToken,
		TokenExpiry:  token.Expiry,
	}

	existingCreds, err := s.repo.GetOAuthCredentials(profileID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return s.repo.SaveOAuthCredentials(creds)
		}
		return fmt.Errorf("failed to get existing credentials: %w", err)
	}

	creds.ID = existingCreds.ID
	return s.repo.UpdateOAuthCredentials(creds)
}

func (s *GoogleCalendarService) refreshTokenIfNeeded(creds *ProfileOAuthCredentials) (*oauth2.Token, error) {
	token := &oauth2.Token{
		AccessToken:  creds.AccessToken,
		RefreshToken: creds.RefreshToken,
		Expiry:       creds.TokenExpiry,
	}

	// Refresh token if it's expired or about to expire (within 5 minutes)
	if time.Until(token.Expiry) < 5*time.Minute {
		newToken, err := s.oauthConf.TokenSource(s.ctx, token).Token()
		if err != nil {
			return nil, fmt.Errorf("failed to refresh token: %w", err)
		}

		// Update the credentials in the database
		creds.AccessToken = newToken.AccessToken
		creds.RefreshToken = newToken.RefreshToken
		creds.TokenExpiry = newToken.Expiry
		
		if err := s.repo.UpdateOAuthCredentials(creds); err != nil {
			return nil, fmt.Errorf("failed to save refreshed token: %w", err)
		}

		return newToken, nil
	}

	return token, nil
}

func (s *GoogleCalendarService) SyncEventToGoogleCalendar(event *Event, addMeetLink bool) error {
	creds, err := s.repo.GetOAuthCredentials(event.ProfileID)
	if err != nil {
		return fmt.Errorf("failed to get OAuth credentials: %w", err)
	}

	token, err := s.refreshTokenIfNeeded(creds)
	if err != nil {
		return fmt.Errorf("token refresh failed: %w", err)
	}

	client := s.oauthConf.Client(s.ctx, token)
	calendarService, err := calendar.NewService(s.ctx, option.WithHTTPClient(client))
	if err != nil {
		return fmt.Errorf("failed to create calendar service: %w", err)
	}

	googleEvent := &calendar.Event{
		Summary:     event.Title,
		Description: event.Description,
		Start: &calendar.EventDateTime{
			DateTime: event.StartTime.Format(time.RFC3339),
		},
		End: &calendar.EventDateTime{
			DateTime: event.EndTime.Format(time.RFC3339),
		},
		Location: event.Venue,
	}

	if addMeetLink {
		googleEvent.ConferenceData = &calendar.ConferenceData{
			CreateRequest: &calendar.CreateConferenceRequest{
				RequestId: uuid.New().String(),
				ConferenceSolutionKey: &calendar.ConferenceSolutionKey{
					Type: "hangoutsMeet",
				},
			},
		}
	}

	var operation func() (*calendar.Event, error)

	if event.GoogleEventID != "" {
		// Update existing event
		operation = func() (*calendar.Event, error) {
			return calendarService.Events.Update("primary", event.GoogleEventID, googleEvent).Do()
		}
	} else {
		// Create new event
		operation = func() (*calendar.Event, error) {
			return calendarService.Events.Insert("primary", googleEvent).
				ConferenceDataVersion(1).
				Do()
		}
	}

	createdOrUpdatedEvent, err := operation()
	if err != nil {
		log.Printf("Google Calendar operation failed: %v", err)
		return fmt.Errorf("calendar operation failed: %w", err)
	}

	// Update our event record with Google's data
	event.GoogleEventID = createdOrUpdatedEvent.Id
	event.GoogleMeetURL = createdOrUpdatedEvent.HangoutLink

	if err := s.repo.UpdateEvent(event); err != nil {
		return fmt.Errorf("failed to update local event record: %w", err)
	}

	return nil
}

func (s *GoogleCalendarService) DeleteEventFromGoogleCalendar(event *Event) error {
	if event.GoogleEventID == "" {
		return nil
	}

	creds, err := s.repo.GetOAuthCredentials(event.ProfileID)
	if err != nil {
		return fmt.Errorf("failed to get OAuth credentials: %w", err)
	}

	token, err := s.refreshTokenIfNeeded(creds)
	if err != nil {
		return fmt.Errorf("token refresh failed: %w", err)
	}

	client := s.oauthConf.Client(s.ctx, token)
	calendarService, err := calendar.NewService(s.ctx, option.WithHTTPClient(client))
	if err != nil {
		return fmt.Errorf("failed to create calendar service: %w", err)
	}

	err = calendarService.Events.Delete("primary", event.GoogleEventID).Do()
	if err != nil {
		log.Printf("Failed to delete Google Calendar event: %v", err)
		return fmt.Errorf("failed to delete calendar event: %w", err)
	}

	return nil
}