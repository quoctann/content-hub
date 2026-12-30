package main

import (
	"github.com/quoctann/content-hub/cmd/app/commands"
)

// @title           Content Hub API
// @version         1.0
// @description     Content Hub API Server.

// @host      localhost:8080
// @BasePath  /

// @securityDefinitions.apikey  CSRFToken
// @in                          header
// @name                        X-CSRF-Token
// @description                 Admin routes need the access_token cookie from /account/login. Writes also need this header to match the csrf_token cookie.
func main() {
	commands.Execute()
}
