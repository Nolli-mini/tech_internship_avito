package main

import (
	"log"
	"os"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"pr-reviewer-service/internal/api"
)

func main() {
	db := initDB()
	migrateDB(db)

	repository := NewRepository(db)
	service := NewService(repository)
	handler := NewHandler(service)

	router := gin.Default()

	// Регистрируем handlers с правильным интерфейсом
	api.RegisterHandlers(router, handler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Server starting on port %s", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatal(err)
	}
}

func initDB() *gorm.DB {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "host=db user=user password=password dbname=myapp port=5432 sslmode=disable"
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info),
	})
	if err != nil {
		log.Fatal("Failed to connect to database:", err)
	}

	return db
}

func migrateDB(db *gorm.DB) {
	// Создаем таблицы в правильном порядке
	err := db.Exec(`
        CREATE TABLE IF NOT EXISTS teams (
            team_name VARCHAR(255) PRIMARY KEY
        );
        
        CREATE TABLE IF NOT EXISTS users (
            user_id VARCHAR(255) PRIMARY KEY,
            username VARCHAR(255) NOT NULL,
            team_name VARCHAR(255) NOT NULL,
            is_active BOOLEAN DEFAULT true
        );
        
        CREATE TABLE IF NOT EXISTS pull_requests (
            pull_request_id VARCHAR(255) PRIMARY KEY,
            pull_request_name VARCHAR(255) NOT NULL,
            author_id VARCHAR(255) NOT NULL,
            status VARCHAR(20) DEFAULT 'OPEN',
            assigned_reviewers JSONB,
            created_at TIMESTAMP,
            merged_at TIMESTAMP
        );
    `).Error

	if err != nil {
		log.Fatal("Failed to execute migration:", err)
	}

	log.Println("Database migration completed successfully")
}
