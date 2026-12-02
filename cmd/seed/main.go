package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"time"

	"github.com/farchanptr/articles-kumparan/config"
	"github.com/lib/pq"
	"github.com/spf13/viper"
)

const (
	totalArticles      = 1_000_000
	syndicationShare   = 300_000
	duplicateAuthors   = 5
	longTailAuthors    = 14_000
	batchSize          = 50_000
	syndicationID      = "author-syndication-001"
	syndicationName    = "Kumparan Wire"
	duplicateAuthorStr = "Budi Santoso"
)

var idSnippets = []string{
	"perkembangan ekonomi digital indonesia terus meningkat pesat tahun ini",
	"timnas sepak bola indonesia mempersiapkan strategi baru menjelang pertandingan",
	"pemerintah meluncurkan kebijakan energi terbarukan untuk industri nasional",
	"inovasi teknologi kecerdasan buatan membantu efisiensi layanan publik",
	"harga komoditas pangan di pasar tradisional mulai stabil pekan ini",
	"startup lokal berhasil meraih pendanaan seri b untuk ekspansi regional",
	"pembangunan infrastruktur transportasi publik dipercepat di kota besar",
	"sektor pariwisata mencatat lonjakan kunjungan wisatawan mancanegara",
}

var enSnippets = []string{
	"distributed backend architecture scales cleanly with proper database indexing",
	"global market sentiment improves following central bank policy updates",
	"engineering teams adopt observability pipelines to diagnose tail latency",
	"cloud native microservices require idempotent writes and connection pooling",
	"renewable energy investments accelerate across southeast asia this quarter",
	"search relevance depends on tokenization choices for bilingual corpora",
	"high throughput read workloads benefit from keyset cursor pagination",
	"software reliability improves when optimistic locking prevents lost updates",
}

var titles = []string{
	"Analisis Ekonomi Digital Indonesia: Market Outlook 2026",
	"Strategi Skalabilitas Backend untuk Traffic Tinggi",
	"Kebijakan Energi Bersih dan Dampaknya bagi Industri Regional",
	"Observability dan Performa PostgreSQL pada Skala Jutaan Baris",
	"Perkembangan Startup Teknologi di Asia Tenggara Tahun Ini",
	"Optimistic Locking and Keyset Pagination in Modern APIs",
	"Laporan Pasar Komoditas dan Inflasi Pangan Kuartal Ini",
	"Membangun Sistem Pencarian Bilingual Indonesia-English yang Cepat",
}

func main() {
	configFile := flag.String("c", "config.yaml", "Config file")
	truncate := flag.Bool("truncate", true, "Truncate existing rows before seeding")
	flag.Parse()

	config.ReadConfig(*configFile)

	sslMode := viper.GetString("database.options.ssl_mode")
	if sslMode == "" {
		sslMode = "disable"
	}
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		viper.GetString("database.host"),
		viper.GetString("database.port"),
		viper.GetString("database.user"),
		viper.GetString("database.password"),
		viper.GetString("database.database"),
		sslMode,
	)

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatalf("ping db: %v", err)
	}

	start := time.Now()
	if *truncate {
		log.Println("Truncating articles and authors...")
		if _, err := db.Exec(`TRUNCATE TABLE articles, authors`); err != nil {
			log.Fatalf("truncate: %v", err)
		}
	}

	log.Println("Seeding authors...")
	if err := seedAuthors(db); err != nil {
		log.Fatalf("seed authors: %v", err)
	}

	log.Printf("Seeding %d articles...\n", totalArticles)
	if err := seedArticles(db); err != nil {
		log.Fatalf("seed articles: %v", err)
	}

	log.Println("Running ANALYZE on authors and articles...")
	if _, err := db.Exec(`ANALYZE authors; ANALYZE articles;`); err != nil {
		log.Fatalf("analyze: %v", err)
	}

	log.Printf("Done seeding %d articles in %s\n", totalArticles, time.Since(start).Round(time.Millisecond))
}

func seedAuthors(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(pq.CopyIn("authors", "id", "name"))
	if err != nil {
		return err
	}

	if _, err := stmt.Exec(syndicationID, syndicationName); err != nil {
		return err
	}

	for i := 1; i <= duplicateAuthors; i++ {
		if _, err := stmt.Exec(fmt.Sprintf("author-dup-%03d", i), duplicateAuthorStr); err != nil {
			return err
		}
	}

	for i := 1; i <= longTailAuthors; i++ {
		if _, err := stmt.Exec(fmt.Sprintf("author-tail-%05d", i), fmt.Sprintf("Author Tail %05d", i)); err != nil {
			return err
		}
	}

	if _, err := stmt.Exec(); err != nil {
		return err
	}
	if err := stmt.Close(); err != nil {
		return err
	}
	return tx.Commit()
}

func seedArticles(db *sql.DB) error {
	rng := rand.New(rand.NewSource(42))
	baseTime := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	for offset := 0; offset < totalArticles; offset += batchSize {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		stmt, err := tx.Prepare(pq.CopyIn("articles", "id", "author_id", "title", "body", "created_at", "version", "updated_at"))
		if err != nil {
			tx.Rollback()
			return err
		}

		limit := offset + batchSize
		if limit > totalArticles {
			limit = totalArticles
		}

		for i := offset; i < limit; i++ {
			var authorID string
			switch {
			case i < syndicationShare:
				authorID = syndicationID
			case i < syndicationShare+250:
				dupIdx := (i-syndicationShare)%duplicateAuthors + 1
				authorID = fmt.Sprintf("author-dup-%03d", dupIdx)
			default:
				tailIdx := rng.Intn(longTailAuthors) + 1
				authorID = fmt.Sprintf("author-tail-%05d", tailIdx)
			}

			title := titles[i%len(titles)]
			if i == 500_000 {
				title = "Panduan Ekosistem Mikroservis dengan Kubernetes"
			}
			body := fmt.Sprintf("%s. %s. Article sequence %d.",
				idSnippets[rng.Intn(len(idSnippets))],
				enSnippets[rng.Intn(len(enSnippets))],
				i,
			)
			createdAt := baseTime.Add(-time.Duration(rng.Intn(365*24*3600)) * time.Second)

			if _, err := stmt.Exec(
				fmt.Sprintf("art-%07d", i+1),
				authorID,
				title,
				body,
				createdAt,
				1,
				createdAt,
			); err != nil {
				tx.Rollback()
				return err
			}
		}

		if _, err := stmt.Exec(); err != nil {
			tx.Rollback()
			return err
		}
		if err := stmt.Close(); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		log.Printf("Seeded %d / %d articles\n", limit, totalArticles)
	}

	return nil
}
