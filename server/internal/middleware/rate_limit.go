package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/example/aall-api/server/internal/http/response"
	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

type visitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

var visitorStore sync.Map

func RateLimit(rps float64, burst int) gin.HandlerFunc {
	if rps <= 0 {
		rps = 8
	}
	if burst <= 0 {
		burst = 24
	}

	return func(c *gin.Context) {
		ip := c.ClientIP()
		now := time.Now()

		value, loaded := visitorStore.Load(ip)
		if !loaded {
			created := &visitor{
				limiter:  rate.NewLimiter(rate.Limit(rps), burst),
				lastSeen: now,
			}
			value, _ = visitorStore.LoadOrStore(ip, created)
		}

		entry := value.(*visitor)
		entry.lastSeen = now

		if !entry.limiter.Allow() {
			response.Error(c, http.StatusTooManyRequests, "rate_limited", "Request rate limit exceeded")
			return
		}

		c.Next()
	}
}

