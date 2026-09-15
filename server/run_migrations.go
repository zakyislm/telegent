package main
import (
    "fmt"
    "os"
    "strings"
    "telegent/config"
    "telegent/database/turso"
    "github.com/joho/godotenv"
)
func main() {
    godotenv.Load(".env")
    cfg, _ := config.Load()
    db, _ := turso.Open(cfg.TursoURL, cfg.TursoAuthToken)
    sqlBytes, _ := os.ReadFile("migrations/001_init_schema.sql")
    
    queries := strings.Split(string(sqlBytes), ";")
    for _, q := range queries {
        q = strings.TrimSpace(q)
        if q == "" { continue }
        _, err := db.Exec(q)
        if err != nil {
            fmt.Println("Error on query:", q, "\nError:", err)
        }
    }
    fmt.Println("Migration run finished")
}
