package main

import (
	"fmt"
	"log"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	// Load environment variables
	if err := godotenv.Load(); err != nil {
		log.Fatalf("Error loading .env file: %v", err)
	}

	// Create database connection string from env
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=%s",
		os.Getenv("DB_HOST"),
		os.Getenv("DB_USER"),
		os.Getenv("DB_PASSWORD"),
		os.Getenv("DB_NAME"),
		os.Getenv("DB_PORT"),
		os.Getenv("DB_SSL_MODE"),
	)

	// Initialize database
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	// Verify database connection
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("Failed to get database instance: %v", err)
	}
	if err := sqlDB.Ping(); err != nil {
		log.Fatalf("Failed to ping database: %v", err)
	}

	// Initialize repository (this will auto-create tables)
	repo := NewGormRepository(db)
	if err := repo.AutoMigrate(); err != nil {
		log.Fatalf("Failed to migrate database: %v", err)
	}

	// Initialize service
	service, err := NewGoogleCalendarService(repo, ".env")
	if err != nil {
		log.Fatalf("Failed to initialize calendar service: %v", err)
	}

	// Initialize controller
	controller := NewCalendarController(service, repo)

	// Set up Gin router
	router := gin.Default()
	controller.RegisterRoutes(router)

	// Start server
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("Server running on port %s", port)
	log.Fatal(router.Run(":" + port))
	// Set trusted proxies (if behind a reverse proxy)
router.SetTrustedProxies([]string{"127.0.0.1"}) // Add your actual proxy IPs here
// After initializing the service
log.Printf("OAuth Config: ClientID=%s, RedirectURL=%s", 
    service.oauthConf.ClientID, 
    service.oauthConf.RedirectURL)
}