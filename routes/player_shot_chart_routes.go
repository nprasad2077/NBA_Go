package routes

import (
    "github.com/gofiber/fiber/v2"
    "github.com/nprasad2077/NBA_Go/controllers"
    "github.com/nprasad2077/NBA_Go/utils/middleware"
    "gorm.io/gorm"
)

// RegisterPlayerShotChartRoutes sets up the shot-chart endpoints
func RegisterPlayerShotChartRoutes(app *fiber.App, db *gorm.DB) {
    api := app.Group("/api/playershotchart")
    // Scraper trigger - never cached
    api.Get("/scrape", middleware.EdgeCache(middleware.NoCache), controllers.ScrapePlayerShotChart(db))
    // Public shot chart query endpoint - 1-day edge cache + 60s browser TTL with stale-while-revalidate
    api.Get("/", middleware.EdgeCache(middleware.SemiDynamic, "nba-shot-charts"), controllers.GetPlayerShotChart(db))
}