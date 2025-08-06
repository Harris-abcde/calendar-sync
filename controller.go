package main

import (
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"golang.org/x/oauth2"
	// "google.golang.org/api/calendar/v3"
)

type CalendarController struct {
	service CalendarService
	repo    Repository
	validate *validator.Validate
}

func NewCalendarController(service CalendarService, repo Repository) *CalendarController {
	return &CalendarController{
		service:  service,
		repo:     repo,
		validate: validator.New(),
	}
}


func (c *CalendarController) InitOAuth(ctx *gin.Context) {
    // Auto-generate a new profile ID
    profileID := uuid.New()
    
    // Log the generated ID for debugging
    log.Printf("Initiating OAuth flow with new profile ID: %s", profileID.String())
    
    // Generate the OAuth URL with the new profile ID as state
    url := c.service.GetOAuthConfig().AuthCodeURL(profileID.String(), oauth2.AccessTypeOffline)
    
    // Return the URL and profile ID in the response
    ctx.JSON(http.StatusOK, gin.H{
        "message": "OAuth initiation successful",
        "profile_id": profileID.String(),
        "oauth_url": url,
    })
}

func (c *CalendarController) HandleOAuthCallback(ctx *gin.Context) {
	code := ctx.Query("code")
	if code == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"error": "Authorization code not provided",
			"details": "Google OAuth callback must include a code parameter",
		})
		return
	}

	profileIDStr := ctx.Query("state")
	profileID, err := uuid.Parse(profileIDStr)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid profile ID in state parameter",
			"received_state": profileIDStr,
			"expected_format": "UUIDv4",
		})
		return
	}

	log.Printf("Exchanging OAuth code for token for profile %s", profileID)
	token, err := c.service.HandleOAuthCallback(code)
	if err != nil {
		log.Printf("OAuth token exchange failed: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to exchange authorization code for token",
			"details": err.Error(),
		})
		return
	}

	log.Printf("Saving OAuth token for profile %s", profileID)
	if err := c.service.SaveToken(profileID, token); err != nil {
		log.Printf("Failed to save token: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to save OAuth credentials",
			"details": err.Error(),
		})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "OAuth authentication successful",
		"profile_id": profileID.String(),
		"token_expiry": token.Expiry,
	})
}

func (c *CalendarController) CreateEvent(ctx *gin.Context) {
    var req EventRequest
    if err := ctx.ShouldBindJSON(&req); err != nil {
        ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
        return
    }

    if err := c.validate.Struct(req); err != nil {
        ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
        return
    }

    startTime, err := time.Parse(time.RFC3339, req.StartTime)
    if err != nil {
        ctx.JSON(http.StatusBadRequest, gin.H{"error": "Invalid start time format"})
        return
    }

    endTime, err := time.Parse(time.RFC3339, req.EndTime)
    if err != nil {
        ctx.JSON(http.StatusBadRequest, gin.H{"error": "Invalid end time format"})
        return
    }

    if endTime.Before(startTime) {
        ctx.JSON(http.StatusBadRequest, gin.H{"error": "End time must be after start time"})
        return
    }

    event := &Event{
        ID:          uuid.New(),
        ProfileID:   req.ProfileID,
        Title:       req.Title,
        StartTime:   startTime,
        EndTime:     endTime,
        Venue:       req.Venue,
        Description: req.Description,
        Type:        req.Type,
        Status:      Active,
    }

    if err := c.repo.CreateEvent(event); err != nil {
        ctx.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create event"})
        return
    }

    // Sync to Google Calendar (best effort, don't fail if this doesn't work)
    if err := c.service.SyncEventToGoogleCalendar(event, true); err != nil {
        ctx.JSON(http.StatusOK, gin.H{
            "message": "Event created but failed to sync with Google Calendar",
            "event":   event,
            "meet_link": event.GoogleMeetURL,
        })
        return
    }

    ctx.JSON(http.StatusCreated, gin.H{
        "event":     event,
        "meet_link": event.GoogleMeetURL,
    })
}// In both CreateEvent and UpdateEvent methods, modify the googleEvent creation:


func (c *CalendarController) UpdateEvent(ctx *gin.Context) {
    eventIDStr := ctx.Param("id")
    eventID, err := uuid.Parse(eventIDStr)
    if err != nil {
        ctx.JSON(http.StatusBadRequest, gin.H{"error": "Invalid event ID"})
        return
    }

    var req EventRequest
    if err := ctx.ShouldBindJSON(&req); err != nil {
        ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
        return
    }

    if err := c.validate.Struct(req); err != nil {
        ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
        return
    }

    startTime, err := time.Parse(time.RFC3339, req.StartTime)
    if err != nil {
        ctx.JSON(http.StatusBadRequest, gin.H{"error": "Invalid start time format"})
        return
    }

    endTime, err := time.Parse(time.RFC3339, req.EndTime)
    if err != nil {
        ctx.JSON(http.StatusBadRequest, gin.H{"error": "Invalid end time format"})
        return
    }

    if endTime.Before(startTime) {
        ctx.JSON(http.StatusBadRequest, gin.H{"error": "End time must be after start time"})
        return
    }

    existingEvent, err := c.repo.GetEventByID(eventID)
    if err != nil {
        ctx.JSON(http.StatusNotFound, gin.H{"error": "Event not found"})
        return
    }

    existingEvent.Title = req.Title
    existingEvent.StartTime = startTime
    existingEvent.EndTime = endTime
    existingEvent.Venue = req.Venue
    existingEvent.Description = req.Description
    existingEvent.Type = req.Type

    if err := c.repo.UpdateEvent(existingEvent); err != nil {
        ctx.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update event"})
        return
    }

    // Sync to Google Calendar (best effort)
    if err := c.service.SyncEventToGoogleCalendar(existingEvent, false); err != nil {
        ctx.JSON(http.StatusOK, gin.H{
            "message": "Event updated but failed to sync with Google Calendar",
            "event":   existingEvent,
            "meet_link": existingEvent.GoogleMeetURL,
        })
        return
    }

    ctx.JSON(http.StatusOK, gin.H{
        "event":     existingEvent,
        "meet_link": existingEvent.GoogleMeetURL,
    })
}
func (c *CalendarController) DeleteEvent(ctx *gin.Context) {
	eventIDStr := ctx.Param("id")
	eventID, err := uuid.Parse(eventIDStr)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Invalid event ID"})
		return
	}

	event, err := c.repo.GetEventByID(eventID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, gin.H{"error": "Event not found"})
		return
	}

	// Delete from Google Calendar first (best effort)
	if err := c.service.DeleteEventFromGoogleCalendar(event); err != nil {
		log.Printf("Failed to delete Google Calendar event: %v", err)
	}

	if err := c.repo.DeleteEvent(eventID); err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete event"})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "Event deleted successfully"})
}

func (c *CalendarController) RegisterRoutes(router *gin.Engine) {
	router.GET("/oauth/init", c.InitOAuth)
	router.GET("/oauth/callback", c.HandleOAuthCallback)
	router.POST("/events", c.CreateEvent)
	router.PUT("/events/:id", c.UpdateEvent)
	router.DELETE("/events/:id", c.DeleteEvent)
}