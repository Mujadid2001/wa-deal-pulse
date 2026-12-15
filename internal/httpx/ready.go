package httpx

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const readyCheckTimeout = 2 * time.Second

type ReadinessChecks struct {
	Postgres func(context.Context) error
	Redis    func(context.Context) error
}

func readyHandler(checks ReadinessChecks) gin.HandlerFunc {
	return func(c *gin.Context) {
		var postgresOK, redisOK bool
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			postgresOK = checkReady(c.Request.Context(), checks.Postgres)
		}()
		go func() {
			defer wg.Done()
			redisOK = checkReady(c.Request.Context(), checks.Redis)
		}()
		wg.Wait()
		status := "unavailable"
		code := http.StatusServiceUnavailable
		if postgresOK && redisOK {
			status = "ok"
			code = http.StatusOK
		} else if postgresOK {
			status = "degraded"
			code = http.StatusOK
		}
		c.JSON(code, gin.H{
			"status":   status,
			"postgres": readyLabel(postgresOK),
			"redis":    readyLabel(redisOK),
		})
	}
}

func checkReady(parent context.Context, check func(context.Context) error) bool {
	if check == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(parent, readyCheckTimeout)
	defer cancel()
	return check(ctx) == nil
}

func readyLabel(ok bool) string {
	if ok {
		return "ok"
	}
	return "down"
}
