package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	_DeliveryHTTP "github.com/farchanptr/articles-kumparan/articles/delivery/http"
	_RepoSQLArticle "github.com/farchanptr/articles-kumparan/articles/repository/sql"
	_UsecaseArticle "github.com/farchanptr/articles-kumparan/articles/usecase"
	"github.com/farchanptr/articles-kumparan/config"
	_ "github.com/farchanptr/articles-kumparan/docs"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/swagger"
	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/lib/pq"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
)

func initDB(configPrefix string) *sql.DB {
	sslMode := viper.GetString(configPrefix + ".options.ssl_mode")
	if sslMode == "" {
		sslMode = "disable"
	}

	connection := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		viper.GetString(configPrefix+".host"),
		viper.GetString(configPrefix+".port"),
		viper.GetString(configPrefix+".user"),
		viper.GetString(configPrefix+".password"),
		viper.GetString(configPrefix+".database"),
		sslMode,
	)

	dbConn, err := sql.Open("postgres", connection)
	if err != nil {
		log.Fatalf("FATAL: Gagal inisialisasi driver DB (%s): %v", configPrefix, err)
	}

	dbConn.SetMaxOpenConns(25)
	dbConn.SetMaxIdleConns(25)
	dbConn.SetConnMaxLifetime(5 * time.Minute)
	dbConn.SetConnMaxIdleTime(2 * time.Minute)

	err = dbConn.Ping()
	if err != nil {
		log.Fatalf("FATAL: Gagal Hubung ke DB (%s): %v", configPrefix, err)
	}

	log.Printf("Koneksi Database (%s) Sukses.", configPrefix)
	return dbConn
}

// @title           Articles API
// @version         1.0
// @description     REST API for managing and searching articles.
// @BasePath        /api
func main() {
	// CLI options parse
	configFile := flag.String("c", "config.yaml", "Config file")
	flag.Parse()

	// Config file
	config.ReadConfig(*configFile)
	viper.AutomaticEnv()

	// Set log level
	switch viper.GetString("server.log_level") {
	case "error":
		log.SetLevel(log.ErrorLevel)
	case "warning":
		log.SetLevel(log.WarnLevel)
	case "info":
		log.SetLevel(log.InfoLevel)
	case "debug":
		log.SetLevel(log.DebugLevel)
	default:
		log.SetLevel(log.InfoLevel)
	}

	db := initDB("database")
	defer db.Close()

	migrationStatus := viper.GetBool("database.status")
	if migrationStatus {
		// Migrate database if any new schema
		driver, err := postgres.WithInstance(db, &postgres.Config{})
		if err == nil {
			mig, err := migrate.NewWithDatabaseInstance(viper.GetString("database.path_migrate"), viper.GetString("database.database"), driver)
			log.Info(viper.GetString("database.path_migrate"))
			if err == nil {
				err = mig.Up()
				if err != nil {
					if err == migrate.ErrNoChange {
						log.Debug("No database migration")
					} else {
						log.Error(err)
					}
				} else {
					log.Info("Migrate database success")
				}
				version, dirty, err := mig.Version()
				if err != nil && err != migrate.ErrNilVersion {
					log.Error(err)
				}
				log.Debug("Current DB version: " + strconv.FormatUint(uint64(version), 10) + "; Dirty: " + strconv.FormatBool(dirty))
			} else {
				log.Warn(err)
			}
		} else {
			log.Warn(err)
		}
	} else {
		log.Info("Migration status is off.....")
	}

	// Initialize HTTP web framework
	app := fiber.New(fiber.Config{
		Prefork:       viper.GetBool("server.prefork"),
		StrictRouting: viper.GetBool("server.strict_routing"),
		CaseSensitive: viper.GetBool("server.case_sensitive"),
		BodyLimit:     viper.GetInt("server.body_limit"),
		ReadTimeout:   time.Duration(viper.GetInt("server.timeout.read")) * time.Second,
		WriteTimeout:  time.Duration(viper.GetInt("server.timeout.write")) * time.Second,
		IdleTimeout:   time.Duration(viper.GetInt("server.timeout.idle")) * time.Second,
	})
	app.Use(recover.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins: strings.Join(viper.GetStringSlice("middleware.allows_origin"), ","),
	}))

	timeout := time.Duration(viper.GetInt("server.timeout.write")) * time.Second
	repoArticle := _RepoSQLArticle.NewSQLArticleRepository(db)
	usecaseArticle := _UsecaseArticle.NewArticleUsecase(repoArticle, timeout)

	// HTTP routing
	basePath := strings.TrimRight(viper.GetString("server.base_path"), "/")
	if !strings.HasPrefix(basePath, "/") {
		basePath = "/" + basePath
	}
	app.Get(basePath+"/", func(c *fiber.Ctx) error {
		return c.SendString("Hello, World!")
	})

	_DeliveryHTTP.RouterAPI(app, basePath, usecaseArticle)

	app.Get("/swagger/*", swagger.New(swagger.Config{
		URL: "/swagger/doc.json",
		CustomStyle: `
        body {
            margin: 0;
        }
    `,
	}))

	log.WithFields(log.Fields{
		"component": "http",
		"framework": "fiber",
		"port":      viper.GetString("server.port"),
	}).Info("HTTP server is running")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Start Fiber HTTP server
	go func() {
		if err := app.Listen(":" + viper.GetString("server.port")); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Info("Shutting down HTTP server...")
	if err := app.ShutdownWithTimeout(10 * time.Second); err != nil {
		log.Errorf("Graceful shutdown failed: %v", err)
	}
}
