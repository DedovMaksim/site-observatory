// Site Observatory MCP — read-only stdio transport.
// Stdout is reserved exclusively for JSON-RPC messages.
package main

import (
 "flag"
 "log"
 "os"
 "path/filepath"

 "example.com/site-observatory/internal/mcp"
 "example.com/site-observatory/internal/observatory"
 "example.com/site-observatory/internal/storage"
)

func main() {
 data := flag.String("data", "./data", "Site Observatory data directory")
 api := flag.String("api", os.Getenv("SO_API_URL"), "Remote HTTPS API origin")
 flag.Parse()
 var service mcp.Service
 if *api != "" {
  remote, err := mcp.NewRemoteService(*api, os.Getenv("SO_API_KEY"))
  if err != nil { log.Fatal(err) }
  service = remote
 } else {
  if os.Getenv("SO_API_KEY") != "" { log.Fatal("SO_API_URL or -api is required when SO_API_KEY is set") }
  dbPath := filepath.Join(*data, "observatory.db")
  if _, err := os.Stat(dbPath); err != nil { log.Fatalf("existing Site Observatory database not found: %v", err) }
  db, err := storage.Open(dbPath)
  if err != nil { log.Fatal(err) }
  defer db.Close()
  service = observatory.New(db)
 }
 server := mcp.Server{Service: service}
 if err := server.Serve(os.Stdin, os.Stdout); err != nil { log.Fatal(err) }
}
