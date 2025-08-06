package main

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository interface {
	AutoMigrate() error
	CreateEvent(event *Event) error
	UpdateEvent(event *Event) error
	DeleteEvent(eventID uuid.UUID) error
	GetEventByID(eventID uuid.UUID) (*Event, error)
	GetOAuthCredentials(profileID uuid.UUID) (*ProfileOAuthCredentials, error)
	SaveOAuthCredentials(creds *ProfileOAuthCredentials) error
	UpdateOAuthCredentials(creds *ProfileOAuthCredentials) error
}

type GormRepository struct {
	db *gorm.DB
}

func NewGormRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func (r *GormRepository) AutoMigrate() error {
    return r.db.AutoMigrate(&Event{}, &ProfileOAuthCredentials{})
}
func (r *GormRepository) CreateEvent(event *Event) error {
	return r.db.Create(event).Error
}

func (r *GormRepository) UpdateEvent(event *Event) error {
	return r.db.Save(event).Error
}

func (r *GormRepository) DeleteEvent(eventID uuid.UUID) error {
	return r.db.Delete(&Event{}, "id = ?", eventID).Error
}

func (r *GormRepository) GetEventByID(eventID uuid.UUID) (*Event, error) {
	var event Event
	err := r.db.First(&event, "id = ?", eventID).Error
	return &event, err
}

func (r *GormRepository) GetOAuthCredentials(profileID uuid.UUID) (*ProfileOAuthCredentials, error) {
	var creds ProfileOAuthCredentials
	err := r.db.First(&creds, "profile_id = ?", profileID).Error
	return &creds, err
}

func (r *GormRepository) SaveOAuthCredentials(creds *ProfileOAuthCredentials) error {
	return r.db.Create(creds).Error
}

func (r *GormRepository) UpdateOAuthCredentials(creds *ProfileOAuthCredentials) error {
	return r.db.Save(creds).Error
}